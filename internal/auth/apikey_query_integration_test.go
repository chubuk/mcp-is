//go:build integration

package auth

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAPIKeyMiddlewareJoinQuery выполняет РОВНО тот SQL, что использует
// APIKeyMiddleware (константа authSelectSQL — нулевой дрейф), на реальной БД:
// главный риск деплоя — упавший JOIN plans/app_installs давал бы 401 всем ключам.
func TestAPIKeyMiddlewareJoinQuery(t *testing.T) {
	pool := setupAuthTestDB(t)
	ctx := context.Background()

	// seed: план по умолчанию (лимит/ключи/ПДн-замок/инструменты/переполоса-стейт), юзер,
	// shop (NULL plan_id → COALESCE → дефолт), установка, ключ.
	mustExec(t, pool, `INSERT INTO plans (name, price, monthly_limit, max_ai_keys, pdn_lock, allowed_tools, is_default, sort_order)
		VALUES ('AuthTest-Старт', 990, 3000, 2, TRUE, 'list_products,list_orders', TRUE, 1)
		ON CONFLICT (name) DO UPDATE SET is_default=TRUE, monthly_limit=3000, max_ai_keys=2, pdn_lock=TRUE, allowed_tools=EXCLUDED.allowed_tools`)
	var planID string
	mustScan(t, pool, `SELECT id FROM plans WHERE name='AuthTest-Старт'`, nil, &planID)

	var userID string
	mustScan(t, pool,
		`INSERT INTO users (nickname, password_hash, billing_exempt) VALUES ('authjoin-tester', 'x', TRUE) RETURNING id`, nil, &userID)
	var shopID string
	mustScan(t, pool,
		`INSERT INTO shops (user_id, shop_url, api_key_id, api_password_encrypted, billing_status, overage_used, clean_months, trial_until, plan_id)
		 VALUES ($1,'authjoin.myinsales.ru','k1','enc','active','2026-05',2,'2026-06-01T00:00:00Z'::timestamptz, $2)
		 RETURNING id`, []any{userID, planID}, &shopID)
	var installID string
	mustScan(t, pool,
		`INSERT INTO app_installs (insales_id, shop_host, api_password_encrypted, status, user_id, shop_id)
		 VALUES ('999777','authjoin.myinsales.ru','enc','installed',$1,$2) RETURNING id`,
		[]any{userID, shopID}, &installID)

	keyHash := "authjoin-test-key-hash"
	mustExec(t, pool,
		`INSERT INTO ai_keys (user_id, key_hash, name, shop_id, connection_name) VALUES ($1,$2,'k',$3,'conn')`,
		userID, keyHash, shopID)

	// Основная ветка: bound key → план, стейт переполосы, триал, insales_id, компед.
	var keyID, gotUserID, gotShopID, allowedTools, billingStatus, overageUsed, insalesID string
	var aiPDN, planPDNLock, userExempt bool
	var planLimit, planMaxKeys, cleanMonths int64
	var billingUntil, trialUntil *time.Time
	var name, connName, shopName, shopURL, capsJSON, policyJSON, settingsJSON string
	var isReadOnly, isDeleteDenied bool
	err := pool.QueryRow(ctx, authSelectSQL, keyHash).Scan(
		&keyID, &gotUserID, &name, &aiPDN, &gotShopID, &connName, &shopName, &shopURL, &capsJSON, &policyJSON,
		&isReadOnly, &isDeleteDenied, &aiPDN, &settingsJSON,
		&planLimit, &planMaxKeys, &planPDNLock, &allowedTools, &billingStatus, &billingUntil, &overageUsed, &cleanMonths, &insalesID, &trialUntil, &userExempt)
	if err != nil {
		t.Fatalf("authSelectSQL failed on seeded data: %v", err)
	}
	if planLimit != 3000 || allowedTools != "list_products,list_orders" {
		t.Fatalf("plan state = (%d,%q), want (3000, csv)", planLimit, allowedTools)
	}
	if !userExempt {
		t.Fatal("billing_exempt must flow through authSelectSQL (seeded TRUE)")
	}
	if planMaxKeys != 2 || !planPDNLock {
		t.Fatalf("plan key/pdn state = (%d,%v), want (2,true)", planMaxKeys, planPDNLock)
	}
	if overageUsed != "2026-05" || cleanMonths != 2 {
		t.Fatalf("overage state = (%q,%d), want (2026-05,2)", overageUsed, cleanMonths)
	}
	if trialUntil == nil || !trialUntil.Equal(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("trial_until = %v, want 2026-06-01", trialUntil)
	}
	if insalesID != "999777" {
		t.Fatalf("insales_id = %q, want 999777", insalesID)
	}
	if gotShopID != shopID || gotUserID != userID {
		t.Fatalf("shop/user ids mismatch")
	}

	// Ветка personal-ключа (без shop): лимит 0, insales_id пуст, NULL'ы сканируются.
	var freeUserID string
	mustScan(t, pool,
		`INSERT INTO users (nickname, password_hash) VALUES ('authjoin-personal', 'x') RETURNING id`, nil, &freeUserID)
	freeHash := "authjoin-personal-key-hash"
	mustExec(t, pool, `INSERT INTO ai_keys (user_id, key_hash, name) VALUES ($1,$2,'free')`, freeUserID, freeHash)
	err = pool.QueryRow(ctx, authSelectSQL, freeHash).Scan(
		&keyID, &gotUserID, &name, &aiPDN, &gotShopID, &connName, &shopName, &shopURL, &capsJSON, &policyJSON,
		&isReadOnly, &isDeleteDenied, &aiPDN, &settingsJSON,
		&planLimit, &planMaxKeys, &planPDNLock, &allowedTools, &billingStatus, &billingUntil, &overageUsed, &cleanMonths, &insalesID, &trialUntil, &userExempt)
	if err != nil {
		t.Fatalf("personal key branch failed: %v", err)
	}
	if gotShopID != "" || insalesID != "" || trialUntil != nil {
		t.Fatalf("personal key must have no shop/insales/trial, got shop=%q insales=%q", gotShopID, insalesID)
	}
	if userExempt {
		t.Fatal("personal user without exemption must scan FALSE")
	}

	// Ветка shop с NULL plan_id: COALESCE → дефолтный план (безлимит-ловушка критика №2).
	var nullPlanShopID string
	mustScan(t, pool,
		`INSERT INTO shops (user_id, shop_url, api_key_id, api_password_encrypted) VALUES ($1,'np.myinsales.ru','k2','enc') RETURNING id`,
		[]any{userID}, &nullPlanShopID)
	npHash := "authjoin-nullplan-key-hash"
	mustExec(t, pool,
		`INSERT INTO ai_keys (user_id, key_hash, name, shop_id, connection_name) VALUES ($1,$2,'np',$3,'c2')`,
		userID, npHash, nullPlanShopID)
	err = pool.QueryRow(ctx, authSelectSQL, npHash).Scan(
		&keyID, &gotUserID, &name, &aiPDN, &gotShopID, &connName, &shopName, &shopURL, &capsJSON, &policyJSON,
		&isReadOnly, &isDeleteDenied, &aiPDN, &settingsJSON,
		&planLimit, &planMaxKeys, &planPDNLock, &allowedTools, &billingStatus, &billingUntil, &overageUsed, &cleanMonths, &insalesID, &trialUntil, &userExempt)
	if err != nil {
		t.Fatalf("NULL plan_id branch failed: %v", err)
	}
	if planLimit != 3000 {
		t.Fatalf("NULL plan_id must resolve to default plan (3000), got %d", planLimit)
	}
	if planMaxKeys != 2 || !planPDNLock {
		t.Fatalf("NULL plan_id must resolve default plan key/pdn state (2,true), got (%d,%v)", planMaxKeys, planPDNLock)
	}
}

func setupAuthTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DB_URL")
	if dbURL == "" {
		dbURL = "postgres://admin:password@localhost:5432/mcp_is?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := pool.Ping(ctx2()); err != nil {
		pool.Close()
		t.Fatalf("ping: %v", err)
	}
	// Схема идемпотентна — как в storage/test_helpers: schema.sql + RunMigrations
	// (колонки pdn_enabled/command_policy/trial_used живут в миграциях, не в schema.sql).
	var one int
	if err := pool.QueryRow(ctx2(), `SELECT 1 FROM information_schema.tables WHERE table_name='users'`).Scan(&one); err != nil {
		schema, err2 := os.ReadFile("../../internal/storage/schema.sql")
		if err2 != nil {
			schema, err2 = os.ReadFile("internal/storage/schema.sql")
		}
		if err2 != nil {
			t.Fatalf("schema.sql unreadable: %v", err2)
		}
		if _, err3 := pool.Exec(ctx2(), string(schema)); err3 != nil {
			t.Fatalf("apply schema: %v", err3)
		}
	}
	storage.RunMigrations(pool)
	t.Cleanup(func() {
		pool.Exec(ctx2(), `DELETE FROM ai_keys WHERE key_hash LIKE 'authjoin-%'`)
		pool.Exec(ctx2(), `DELETE FROM app_installs WHERE insales_id='999777'`)
		pool.Exec(ctx2(), `DELETE FROM shops WHERE shop_url IN ('authjoin.myinsales.ru','np.myinsales.ru')`)
		pool.Exec(ctx2(), `DELETE FROM users WHERE nickname IN ('authjoin-tester','authjoin-personal')`)
		pool.Exec(ctx2(), `DELETE FROM plans WHERE name='AuthTest-Старт'`)
		pool.Close()
	})
	return pool
}

func mustExec(t *testing.T, pool *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx2(), q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func mustScan(t *testing.T, pool *pgxpool.Pool, q string, args []any, dest ...any) {
	t.Helper()
	if err := pool.QueryRow(ctx2(), q, args...).Scan(dest...); err != nil {
		t.Fatalf("scan %q: %v", q, err)
	}
}

func ctx2() context.Context { return context.Background() }
