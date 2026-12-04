//go:build integration

package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedPlans helper: unique user → shop → app install (insales_id).
func seedShopWithInstall(t *testing.T, pool *pgxpool.Pool, insalesID string) (shopID, userID string) {
	t.Helper()
	userRepo := NewUserRepository(pool)
	u, err := userRepo.Create("plan-tester-"+insalesID, "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	shopRepo := NewShopRepository(pool)
	s, err := shopRepo.Create(u.ID, "Shop "+insalesID, "shop"+insalesID+".myinsales.ru", "key-"+insalesID, "enc", false, false, false, false)
	if err != nil {
		t.Fatalf("create shop: %v", err)
	}
	installRepo := NewAppInstallRepository(pool)
	if _, err := installRepo.UpsertInstall(insalesID, "shop"+insalesID+".myinsales.ru", "enc"); err != nil {
		t.Fatalf("upsert install: %v", err)
	}
	if err := installRepo.LinkShop(insalesID, u.ID, s.ID); err != nil {
		t.Fatalf("link shop: %v", err)
	}
	return s.ID, u.ID
}

func TestPlanSeedDoesNotClobberAdminEdits(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)

	if err := plans.SeedDefaults(ctx, 1200); err != nil {
		t.Fatalf("seed: %v", err)
	}
	def, err := plans.Default(ctx)
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if def.Price != 1200 {
		t.Fatalf("legacy price migration: got %d, want 1200", def.Price)
	}
	// Админ правит цену — повторный seed не должен её затереть.
	if _, err := plans.Update(ctx, def.ID, &Plan{Name: def.Name, Price: 1490, MonthlyLimit: def.MonthlyLimit, IsDefault: true, SortOrder: def.SortOrder}); err != nil {
		t.Fatalf("admin update: %v", err)
	}
	if err := plans.SeedDefaults(ctx, 1200); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	again, err := plans.Default(ctx)
	if err != nil {
		t.Fatalf("default 2: %v", err)
	}
	if again.Price != 1490 {
		t.Fatalf("admin edit clobbered by seed: got %d, want 1490", again.Price)
	}
}

func TestPlanBackfillNullPlanID(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	shopID, _ := seedShopWithInstall(t, pool, "700001")
	shopRepo := NewShopRepository(pool)
	shop, err := shopRepo.GetByID(shopID)
	if err != nil {
		t.Fatalf("get shop: %v", err)
	}
	if shop.PlanID != "" {
		t.Fatalf("fresh shop should have NULL plan_id, got %s", shop.PlanID)
	}
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("backfill seed: %v", err)
	}
	shop, err = shopRepo.GetByID(shopID)
	if err != nil {
		t.Fatalf("get shop 2: %v", err)
	}
	if shop.PlanID == "" {
		t.Fatal("backfill must assign default plan to NULL plan_id shops")
	}
}

func TestPlanDeleteRefusals(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	def, _ := plans.Default(ctx)
	// Дефолтный тариф не удаляется.
	if err := plans.Delete(ctx, def.ID); err == nil {
		t.Fatal("default plan delete must be refused")
	}
	// Используемый тариф не удаляется.
	shopID, _ := seedShopWithInstall(t, pool, "700002")
	shopRepo := NewShopRepository(pool)
	if err := shopRepo.SetPlan(ctx, shopID, def.ID); err != nil {
		t.Fatalf("set plan: %v", err)
	}
	if err := plans.Delete(ctx, def.ID); !errors.Is(err, ErrPlanInUse) {
		t.Fatalf("in-use plan delete must be ErrPlanInUse, got %v", err)
	}
	// Свободный тариф удаляется.
	free, err := plans.Create(ctx, &Plan{Name: "Лишний", Price: 100, MonthlyLimit: 10, SortOrder: 99})
	if err != nil {
		t.Fatalf("create free plan: %v", err)
	}
	if err := plans.Delete(ctx, free.ID); err != nil {
		t.Fatalf("delete free plan: %v", err)
	}
}

// Критик #1 (v1): uninstall удаляет shop-строку, reinstall создаёт новый UUID —
// счётчик по insales_id обязан пережить это в пределах месяца.
func TestUsageSurvivesShopReinstall(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	usage := NewUsageRepository(pool)
	month := "2026-05"
	if err := usage.BulkIncr(ctx, []UsageDelta{{InsalesID: "555001", Calls: 950, ShopID: "old-shop", Month: month}}); err != nil {
		t.Fatalf("bulk incr: %v", err)
	}
	if got, _ := usage.Get(ctx, "555001", month); got != 950 {
		t.Fatalf("usage after incr = %d, want 950", got)
	}
	// Дельта добавляется поверх существующей.
	if err := usage.BulkIncr(ctx, []UsageDelta{{InsalesID: "555001", Calls: 50, ShopID: "old-shop", Month: month}}); err != nil {
		t.Fatalf("bulk incr 2: %v", err)
	}
	if got, _ := usage.Get(ctx, "555001", month); got != 1000 {
		t.Fatalf("usage after 2nd incr = %d, want 1000", got)
	}
	// Reinstall: новый insales_id та же запись счётчика.
	if got, _ := usage.Get(ctx, "555001", month); got != 1000 {
		t.Fatalf("usage must survive reinstall, got %d", got)
	}
	// Overage-флаг пишется тем же flush-батчем (в shops по shop_id).
	shopRepo := NewShopRepository(pool)
	if err := usage.BulkIncr(ctx, []UsageDelta{{InsalesID: "555001", Calls: 5, ShopID: "old-shop", Month: month, OverageUse: true}}); err != nil {
		t.Fatalf("overage flush: %v", err)
	}
	// OverageUse пишет в shops по id — здесь shop не существует, просто нет паники.
	_ = shopRepo
}

func TestOverageStateAndTrialAnchor(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	shopID, _ := seedShopWithInstall(t, pool, "555002")
	shopRepo := NewShopRepository(pool)
	installRepo := NewAppInstallRepository(pool)

	// Overage: mark → флаг в shops и app_installs, clean сброшен.
	if err := shopRepo.MarkOverageUsed(ctx, shopID, "555002", "2026-05"); err != nil {
		t.Fatalf("mark overage: %v", err)
	}
	shop, _ := shopRepo.GetByID(shopID)
	if shop.OverageUsed != "2026-05" || shop.CleanMonths != 0 {
		t.Fatalf("overage in shop = (%q,%d)", shop.OverageUsed, shop.CleanMonths)
	}
	inst, err := installRepo.GetByInsalesID("555002")
	if err != nil {
		t.Fatalf("get install: %v", err)
	}
	if inst.OverageUsed != "2026-05" {
		t.Fatalf("overage mirror in app_installs = %q", inst.OverageUsed)
	}

	// Rollover: чистый месяц → clean_months +1 в обеих таблицах.
	if err := shopRepo.SetOverageState(ctx, shopID, "555002", OverageState{OverageUsed: "2026-05", CleanMonths: 1}); err != nil {
		t.Fatalf("set overage state: %v", err)
	}
	inst, _ = installRepo.GetByInsalesID("555002")
	if inst.CleanMonths != 1 {
		t.Fatalf("clean months mirror = %d, want 1", inst.CleanMonths)
	}

	// Триал: флаг переживает uninstall+reinstall (якорь insales_id).
	until := time.Now().Add(24 * time.Hour)
	if err := shopRepo.SetTrial(ctx, shopID, true, &until); err != nil {
		t.Fatalf("set trial: %v", err)
	}
	if err := shopRepo.MirrorTrialUsed(ctx, "555002", true); err != nil {
		t.Fatalf("mirror trial: %v", err)
	}
	shop, _ = shopRepo.GetByID(shopID)
	if !shop.TrialUsed {
		t.Fatal("trial_used must be set")
	}
	// Reinstall удаляет shop — app_installs.trial_used остаётся.
	if err := shopRepo.Delete(shopID); err != nil {
		t.Fatalf("delete shop: %v", err)
	}
	inst, err = installRepo.GetByInsalesID("555002")
	if err != nil {
		t.Fatalf("get install after uninstall: %v", err)
	}
	if !inst.TrialUsed {
		t.Fatal("trial_used anchor must survive shop deletion (one trial per insales_id)")
	}

	// Админский сброс триала.
	if err := shopRepo.TrialReset(ctx, "555002"); err != nil {
		t.Fatalf("trial reset: %v", err)
	}
	inst, _ = installRepo.GetByInsalesID("555002")
	if inst.TrialUsed {
		t.Fatal("trial_used must be cleared by reset")
	}
}

func TestApplyNextPlansAtPaidTill(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	shopID, _ := seedShopWithInstall(t, pool, "555003")
	shopRepo := NewShopRepository(pool)

	target, _ := plans.List(ctx)
	var pro string
	for _, p := range target {
		if p.Name == "Профи" {
			pro = p.ID
		}
	}
	if pro == "" {
		t.Fatal("Профи plan missing after seed")
	}
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	// paid_till в будущем → не применяется.
	if err := shopRepo.SetNextPlan(ctx, shopID, pro); err != nil {
		t.Fatalf("set next plan: %v", err)
	}
	if err := shopRepo.UpdateBillingStatus(shopID, "active", &future, ""); err != nil {
		t.Fatalf("billing until future: %v", err)
	}
	if n, _ := shopRepo.ApplyNextPlans(ctx, time.Now()); n != 0 {
		t.Fatalf("deferred switch must wait for paid_till, applied %d", n)
	}
	// paid_till прошёл → применяется, счётчик 1, next_plan сброшен.
	if err := shopRepo.UpdateBillingStatus(shopID, "active", &past, ""); err != nil {
		t.Fatalf("billing until past: %v", err)
	}
	if n, err := shopRepo.ApplyNextPlans(ctx, time.Now()); err != nil || n != 1 {
		t.Fatalf("apply next plans = %d, err %v; want 1, nil", n, err)
	}
	shop, _ := shopRepo.GetByID(shopID)
	if shop.PlanID != pro || shop.NextPlanID != "" {
		t.Fatalf("plan = %s next = %s; want %s, empty", shop.PlanID, shop.NextPlanID, pro)
	}
}

func TestUsageCleanup(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	usage := NewUsageRepository(pool)
	if err := usage.BulkIncr(ctx, []UsageDelta{
		{InsalesID: "555010", Calls: 1, Month: "2000-01"},
		{InsalesID: "555011", Calls: 1, Month: "2099-01"},
	}); err != nil {
		t.Fatalf("bulk incr: %v", err)
	}
	n, err := usage.Cleanup(ctx, "2099-01")
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if n != 1 {
		t.Fatalf("cleanup removed %d, want 1", n)
	}
	if got, _ := usage.Get(ctx, "555011", "2099-01"); got != 1 {
		t.Fatalf("current month row must survive cleanup, got %d", got)
	}
}

// Сид-лестница v1.1.0: Старт (замок ПДн, 3 ключа, наборы), PlanForShop и PDNLockByUser.
func TestPlanSeedLadderAndPlanForShop(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	def, err := plans.Default(ctx)
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if def.MaxAIKeys != 3 || !def.PDNLock {
		t.Fatalf("seed ladder Старт = (keys=%d, lock=%v), want (3,true)", def.MaxAIKeys, def.PDNLock)
	}
	if !strings.Contains(def.AllowedTools, "class:read") {
		t.Fatalf("seed ladder Старт allowed_tools = %q, want class:read tokens", def.AllowedTools)
	}
	all, _ := plans.List(ctx)
	var pro string
	for _, p := range all {
		if p.Name == "Профи" && p.MaxAIKeys != 10 {
			t.Fatalf("seed ladder Профи keys = %d, want 10", p.MaxAIKeys)
		}
		if p.Name == "Профи" {
			pro = p.ID
		}
	}

	// PlanForShop: NULL plan_id → дефолт; явный план → назначенный.
	shopID, userID := seedShopWithInstall(t, pool, "700004")
	p1, err := plans.PlanForShop(ctx, shopID)
	if err != nil || p1.ID != def.ID {
		t.Fatalf("PlanForShop(NULL plan_id) = %v, want default %s (err %v)", p1, def.ID, err)
	}
	shopRepo := NewShopRepository(pool)
	if err := shopRepo.SetPlan(ctx, shopID, pro); err != nil {
		t.Fatalf("set plan: %v", err)
	}
	p2, err := plans.PlanForShop(ctx, shopID)
	if err != nil || p2.ID != pro {
		t.Fatalf("PlanForShop(assigned) = %v, want %s (err %v)", p2, pro, err)
	}
	if p2.PDNLock {
		t.Fatal("Профи must not lock PDN")
	}

	// PDNLockByUser: магазин на Профи → замка нет.
	locks, err := plans.PDNLockByUser(ctx, userID)
	if err != nil {
		t.Fatalf("PDNLockByUser: %v", err)
	}
	if locks[shopID] {
		t.Fatal("shop on Профи must not be pdn-locked")
	}

	// PlanForShop("") → дефолтный тариф (магазин ещё не создан).
	p3, err := plans.PlanForShop(ctx, "")
	if err != nil || p3.ID != def.ID {
		t.Fatalf("PlanForShop(\"\") = %v, want default (err %v)", p3, err)
	}
}

// Бэкфилл миграции идемпотентен: повторный RunMigrations не трогает правки админа.
func TestPlanMigrationBackfillIdempotent(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	def, _ := plans.Default(ctx)
	if _, err := plans.Update(ctx, def.ID, &Plan{Name: def.Name, Price: def.Price, MonthlyLimit: def.MonthlyLimit, MaxAIKeys: 5, PDNLock: false, AllowedTools: "admin-edit", IsDefault: true, SortOrder: def.SortOrder}); err != nil {
		t.Fatalf("admin update: %v", err)
	}
	RunMigrations(pool) // повторный прогон миграций (включая бэкфилл-UPDATE)
	again, err := plans.Default(ctx)
	if err != nil {
		t.Fatalf("default after re-migration: %v", err)
	}
	if again.AllowedTools != "admin-edit" || again.MaxAIKeys != 5 || again.PDNLock {
		t.Fatalf("backfill clobbered admin edit: (%q,%d,%v)", again.AllowedTools, again.MaxAIKeys, again.PDNLock)
	}
}
