//go:build integration

package core

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestGetClientBillingExempt — компед-владелец проходит биллинг-гейт даже с
// unpaid/просроченным кэшем (bypass целиком: у компед нет charge), а платящий
// владелец с тем же кэшем блокируется.
func TestGetClientBillingExempt(t *testing.T) {
	pool := setupManagerTestDB(t)
	ctx := context.Background()

	users := storage.NewUserRepository(pool)
	shops := storage.NewShopRepository(pool)

	comped, err := users.Create("gate-exempt", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := users.SetBillingExempt(context.Background(), comped.ID, true); err != nil {
		t.Fatalf("set exempt: %v", err)
	}
	paying, err := users.Create("gate-paying", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user 2: %v", err)
	}

	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	password, _ := aes.Encrypt("shop-password")

	mkShop := func(user string, host string) *storage.Shop {
		s, err := shops.Create(user, "Shop "+host, host, "key-"+host, password, false, false, false, false)
		if err != nil {
			t.Fatalf("create shop: %v", err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE shops SET billing_status='unpaid', billing_until=$2::timestamptz WHERE id=$1`,
			s.ID, "2026-01-01T00:00:00Z"); err != nil {
			t.Fatalf("set unpaid: %v", err)
		}
		return s
	}
	exemptShop := mkShop(comped.ID, "gate-exempt.myinsales.ru")
	payingShop := mkShop(paying.ID, "gate-paying.myinsales.ru")

	mgr := NewAccountManager(shops, aes, false, 990, nil) // billingPrice=990 > 0

	// Компед: gate bypass — клиент возвращается несмотря на unpaid/просроченный until.
	ectx := context.WithValue(context.Background(), auth.UserIDKey, comped.ID)
	ectx = context.WithValue(ectx, auth.ShopIDKey, exemptShop.ID)
	ectx = context.WithValue(ectx, auth.UserBillingExemptKey, true)
	client, _, err := mgr.GetClient(ectx)
	if err != nil || client == nil {
		t.Fatalf("exempt GetClient = (%v, %v); want client, nil", client, err)
	}

	// Платящий: тот же unpaid-кэш с истёкшим until → блокируется (until проверяется
	// раньше статуса — именно поэтому компеду нужен bypass целиком).
	pctx := context.WithValue(context.Background(), auth.UserIDKey, paying.ID)
	pctx = context.WithValue(pctx, auth.ShopIDKey, payingShop.ID)
	if _, _, err := mgr.GetClient(pctx); !errors.Is(err, ErrBillingExpired) {
		t.Fatalf("paying GetClient err = %v, want ErrBillingExpired", err)
	}

	_ = time.Now()
}

func setupManagerTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DB_URL")
	if dbURL == "" {
		dbURL = "postgres://admin:password@localhost:5432/mcp_is?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("ping: %v", err)
	}
	var one int
	if err := pool.QueryRow(context.Background(), `SELECT 1 FROM information_schema.tables WHERE table_name='users'`).Scan(&one); err != nil {
		schema, err2 := os.ReadFile("../../internal/storage/schema.sql")
		if err2 != nil {
			schema, err2 = os.ReadFile("internal/storage/schema.sql")
		}
		if err2 != nil {
			t.Fatalf("schema.sql unreadable: %v", err2)
		}
		if _, err3 := pool.Exec(context.Background(), string(schema)); err3 != nil {
			t.Fatalf("apply schema: %v", err3)
		}
	}
	storage.RunMigrations(pool)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM ai_keys`)
		pool.Exec(context.Background(), `DELETE FROM app_installs`)
		pool.Exec(context.Background(), `DELETE FROM shops`)
		pool.Exec(context.Background(), `DELETE FROM users`)
		pool.Close()
	})
	return pool
}
