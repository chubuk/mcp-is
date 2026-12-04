//go:build integration

package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/integration/insales"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestBillingExemptNoCharges — компед-пользователь: EnsureTrial/SwitchPlan не
// создают charge вообще (ноль обращений к InSales), SwitchPlan возвращает immediate.
func TestBillingExemptNoCharges(t *testing.T) {
	pool := setupCompedTestDB(t)
	ctx := context.Background()

	users := storage.NewUserRepository(pool)
	shops := storage.NewShopRepository(pool)
	plans := storage.NewPlanRepository(pool)
	installs := storage.NewAppInstallRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}

	comped, err := users.Create("comped-owner", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := users.SetBillingExempt(ctx, comped.ID, true); err != nil {
		t.Fatalf("set exempt: %v", err)
	}
	normal, err := users.Create("paying-owner", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user 2: %v", err)
	}

	cs, err := shops.Create(comped.ID, "Comped Shop", "comped.myinsales.ru", "k1", "enc", false, false, false, false)
	if err != nil {
		t.Fatalf("create shop: %v", err)
	}
	ns, err := shops.Create(normal.ID, "Paying Shop", "paying.myinsales.ru", "k2", "enc", false, false, false, false)
	if err != nil {
		t.Fatalf("create shop 2: %v", err)
	}
	for _, s := range []*storage.Shop{cs, ns} {
		if _, err := installs.UpsertInstall("77700"+s.ID[:4], s.ShopURL, "enc"); err != nil {
			t.Fatalf("upsert install: %v", err)
		}
		if err := installs.LinkShop("77700"+s.ID[:4], s.UserID, s.ID); err != nil {
			t.Fatalf("link shop: %v", err)
		}
	}

	var pro string
	list, _ := plans.List(ctx)
	for _, p := range list {
		if p.Name == "Профи" {
			pro = p.ID
		}
	}
	if pro == "" {
		t.Fatal("Профи missing after seed")
	}

	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	svc := NewBillingService(plans, shops, installs, storage.NewUsageRepository(pool), users, aes, "app-key")

	chargeCalls, clientCalls := 0, 0
	svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
		chargeCalls++
		return nil, nil // chargeNone — обычная механика; exempt-путь сюда не доходит
	}
	svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
		clientCalls++
		return nil
	}

	if _, err := svc.EnsureTrial(ctx, cs.ID, time.Now()); err != nil {
		t.Fatalf("EnsureTrial exempt: %v", err)
	}
	p, charge, immediate, err := svc.SwitchPlan(ctx, cs.ID, pro)
	if err != nil || !immediate || charge != nil || p == nil || p.ID != pro {
		t.Fatalf("SwitchPlan exempt = (%v,%v,%v,%v), want plan+nil+true+nil", p, charge, immediate, err)
	}
	if chargeCalls != 0 || clientCalls != 0 {
		t.Fatalf("exempt user must produce zero InSales calls, got charge=%d client=%d", chargeCalls, clientCalls)
	}

	// Контраст: платящий пользователь — fetchCharge вызывается (обычная механика).
	if _, _, _, err := svc.SwitchPlan(ctx, ns.ID, pro); err != nil {
		t.Fatalf("SwitchPlan paying: %v", err)
	}
	if chargeCalls == 0 {
		t.Fatal("paying user must hit fetchCharge")
	}
}

func setupCompedTestDB(t *testing.T) *pgxpool.Pool {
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
		schema, err2 := os.ReadFile("schema.sql")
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
		pool.Exec(context.Background(), `DELETE FROM usage_counters`)
		pool.Exec(context.Background(), `DELETE FROM plans`)
		pool.Close()
	})
	return pool
}
