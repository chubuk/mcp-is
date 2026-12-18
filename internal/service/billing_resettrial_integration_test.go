//go:build integration

package service

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/integration/insales"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestResetTrialFailClosed — ResetTrial не мутирует триал-флаги, когда состояние
// подписки неизвестно (ошибка чтения charge, магазин недоступен, установка не
// привязана), и сбрасывает их только на неоплаченном магазине
// (chargeNone/pending — DELETE при charge != nil).
func TestResetTrialFailClosed(t *testing.T) {
	pool := setupCompedTestDB(t)
	ctx := context.Background()

	users := storage.NewUserRepository(pool)
	shops := storage.NewShopRepository(pool)
	plans := storage.NewPlanRepository(pool)
	installs := storage.NewAppInstallRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	aes, err := auth.NewAESCipher("12345678901234567890123456789012")
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	svc := NewBillingService(plans, shops, installs, storage.NewUsageRepository(pool), users, aes, "app-key")

	// Создать user+shop+привязанную install и проставить триал-флаги.
	linked := func(t *testing.T, insalesID string) string {
		t.Helper()
		owner, err := users.Create("reset-"+insalesID, "", "", "", "", "x")
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		s, err := shops.Create(owner.ID, "Reset Shop "+insalesID, insalesID+".myinsales.ru", "k", "enc", false, false, false, false)
		if err != nil {
			t.Fatalf("create shop: %v", err)
		}
		if _, err := installs.UpsertInstall(insalesID, s.ShopURL, "enc"); err != nil {
			t.Fatalf("upsert install: %v", err)
		}
		if err := installs.LinkShop(insalesID, owner.ID, s.ID); err != nil {
			t.Fatalf("link shop: %v", err)
		}
		until := time.Now().AddDate(0, 0, 7)
		if err := svc.markTrialUsed(ctx, s.ID, insalesID, &until); err != nil {
			t.Fatalf("mark trial used: %v", err)
		}
		return s.ID
	}

	flags := func(t *testing.T, insalesID string) (bool, bool) {
		t.Helper()
		var shopsFlag, instFlag bool
		if err := pool.QueryRow(ctx, `SELECT trial_used FROM shops
			WHERE id = (SELECT shop_id FROM app_installs WHERE insales_id=$1)`, insalesID).Scan(&shopsFlag); err != nil {
			t.Fatalf("shops trial_used: %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT trial_used FROM app_installs WHERE insales_id=$1`, insalesID).Scan(&instFlag); err != nil {
			t.Fatalf("app_installs trial_used: %v", err)
		}
		return shopsFlag, instFlag
	}

	t.Run("fetch error — отказ, флаги целы", func(t *testing.T) {
		id := "699101"
		linked(t, id)
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return nil, errors.New("insales down")
		}
		if err := svc.ResetTrial(ctx, id); err == nil || !strings.Contains(err.Error(), "не удалось прочитать подписку") {
			t.Fatalf("ResetTrial fetch-error = %v, want подписка-ошибка", err)
		}
		if sf, inf := flags(t, id); !sf || !inf {
			t.Fatalf("flags after fetch-error: shops=%v installs=%v, want true/true", sf, inf)
		}
	})

	t.Run("магазин недоступен — отказ, флаги целы", func(t *testing.T) {
		id := "699102"
		linked(t, id)
		// Отдельная роль без прав на shops: GetByInsalesID работает,
		// shops.GetByID падает — путь «ShopID есть, магазин не читается».
		// Гранты создают зависимость для DROP ROLE — сначала DROP OWNED.
		for _, q := range []string{`DROP OWNED BY reset_noperm`, `DROP ROLE IF EXISTS reset_noperm`} {
			_, _ = pool.Exec(ctx, q) // роли может не быть
		}
		if _, err := pool.Exec(ctx, `CREATE ROLE reset_noperm LOGIN PASSWORD 'reset-noperm-pw'`); err != nil {
			t.Fatalf("create role: %v", err)
		}
		if _, err := pool.Exec(ctx, `GRANT SELECT ON app_installs TO reset_noperm`); err != nil {
			t.Fatalf("grant: %v", err)
		}
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = pool.Exec(bg, `DROP OWNED BY reset_noperm`)
			_, _ = pool.Exec(bg, `DROP ROLE IF EXISTS reset_noperm`)
		})

		u, err := url.Parse(os.Getenv("TEST_DB_URL"))
		if err != nil {
			t.Fatalf("TEST_DB_URL: %v", err)
		}
		if u.Path == "" {
			u.Path = "/mcp_is"
		}
		u.User = url.UserPassword("reset_noperm", "reset-noperm-pw")
		restricted, err := pgxpool.New(ctx, u.String())
		if err != nil {
			t.Fatalf("restricted pool: %v", err)
		}
		defer restricted.Close()

		rsvc := NewBillingService(storage.NewPlanRepository(restricted), storage.NewShopRepository(restricted),
			storage.NewAppInstallRepository(restricted), storage.NewUsageRepository(restricted), nil, aes, "app-key")
		rsvc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			t.Fatal("fetchCharge не должен вызываться до проверки магазина")
			return nil, nil
		}
		if err := rsvc.ResetTrial(ctx, id); err == nil || !strings.Contains(err.Error(), "магазин не найден") {
			t.Fatalf("ResetTrial shop-error = %v, want «магазин не найден»", err)
		}
		if sf, inf := flags(t, id); !sf || !inf {
			t.Fatalf("flags after shop-error: shops=%v installs=%v, want true/true", sf, inf)
		}
	})

	t.Run("установка не привязана — отказ", func(t *testing.T) {
		id := "699103"
		owner, err := users.Create("reset-"+id, "", "", "", "", "x")
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		s, err := shops.Create(owner.ID, "Reset Shop "+id, id+".myinsales.ru", "k", "enc", false, false, false, false)
		if err != nil {
			t.Fatalf("create shop: %v", err)
		}
		if _, err := installs.UpsertInstall(id, s.ShopURL, "enc"); err != nil {
			t.Fatalf("upsert install: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE app_installs SET trial_used=TRUE WHERE insales_id=$1`, id); err != nil {
			t.Fatalf("set trial flag: %v", err)
		}
		if err := svc.ResetTrial(ctx, id); err == nil || !strings.Contains(err.Error(), "не привязана") {
			t.Fatalf("ResetTrial unbound = %v, want отказ «не привязана»", err)
		}
		var flag bool
		if err := pool.QueryRow(ctx, `SELECT trial_used FROM app_installs WHERE insales_id=$1`, id).Scan(&flag); err != nil || !flag {
			t.Fatalf("flag after unbound: flag=%v err=%v, want true", flag, err)
		}
	})

	t.Run("chargeNone — сброс без DELETE", func(t *testing.T) {
		id := "699104"
		linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return nil, nil
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++
			return nil
		}
		if err := svc.ResetTrial(ctx, id); err != nil {
			t.Fatalf("ResetTrial chargeNone: %v", err)
		}
		if clientCalls != 0 {
			t.Fatalf("chargeNone must not DELETE, clientCalls=%d", clientCalls)
		}
		if sf, inf := flags(t, id); sf || inf {
			t.Fatalf("flags after chargeNone: shops=%v installs=%v, want false/false", sf, inf)
		}
	})

	t.Run("pending — DELETE + сброс", func(t *testing.T) {
		id := "699105"
		linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return map[string]any{"monthly": 490}, nil // без paid_till/trial/blocked = pending
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++
			return nil
		}
		if err := svc.ResetTrial(ctx, id); err != nil {
			t.Fatalf("ResetTrial pending: %v", err)
		}
		if clientCalls != 1 {
			t.Fatalf("pending must DELETE once, clientCalls=%d", clientCalls)
		}
		if sf, inf := flags(t, id); sf || inf {
			t.Fatalf("flags after pending: shops=%v installs=%v, want false/false", sf, inf)
		}
	})

	t.Run("живой paid-charge — отказ, флаги целы", func(t *testing.T) {
		id := "699106"
		linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return map[string]any{"paid_till": time.Now().AddDate(0, 1, 0).Format(time.RFC3339)}, nil
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++
			return nil
		}
		if err := svc.ResetTrial(ctx, id); err == nil || !strings.Contains(err.Error(), "активном платном/триальном периоде") {
			t.Fatalf("ResetTrial live-paid = %v, want отказ «активном платном/триальном периоде»", err)
		}
		if clientCalls != 0 {
			t.Fatalf("live-paid must not DELETE, clientCalls=%d", clientCalls)
		}
		if sf, inf := flags(t, id); !sf || !inf {
			t.Fatalf("flags after live-paid: shops=%v installs=%v, want true/true", sf, inf)
		}
	})

	t.Run("истёкший paid-charge — DELETE + сброс", func(t *testing.T) {
		id := "699107"
		linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			// paid_till был, но истёк — период закончился, магазин не оплачен.
			return map[string]any{"paid_till": time.Now().AddDate(0, 0, -10).Format(time.RFC3339)}, nil
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++
			return nil
		}
		if err := svc.ResetTrial(ctx, id); err != nil {
			t.Fatalf("ResetTrial expired-paid: %v", err)
		}
		if clientCalls != 1 {
			t.Fatalf("expired-paid must DELETE once, clientCalls=%d", clientCalls)
		}
		if sf, inf := flags(t, id); sf || inf {
			t.Fatalf("flags after expired-paid: shops=%v installs=%v, want false/false", sf, inf)
		}
	})
}

// TestEnsureTrialExpiredPaid — EnsureTrial с истёкшим paid-charge: DELETE +
// новый триал-charge; с живым paid-charge — mark-used без обращений к InSales.
func TestEnsureTrialExpiredPaid(t *testing.T) {
	pool := setupCompedTestDB(t)
	ctx := context.Background()

	users := storage.NewUserRepository(pool)
	shops := storage.NewShopRepository(pool)
	plans := storage.NewPlanRepository(pool)
	installs := storage.NewAppInstallRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	aes, err := auth.NewAESCipher("12345678901234567890123456789012")
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	svc := NewBillingService(plans, shops, installs, storage.NewUsageRepository(pool), users, aes, "app-key")

	linked := func(t *testing.T, insalesID string) string {
		t.Helper()
		owner, err := users.Create("ensure-"+insalesID, "", "", "", "", "x")
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		s, err := shops.Create(owner.ID, "Ensure Shop "+insalesID, insalesID+".myinsales.ru", "k", "enc", false, false, false, false)
		if err != nil {
			t.Fatalf("create shop: %v", err)
		}
		if _, err := installs.UpsertInstall(insalesID, s.ShopURL, "enc"); err != nil {
			t.Fatalf("upsert install: %v", err)
		}
		if err := installs.LinkShop(insalesID, owner.ID, s.ID); err != nil {
			t.Fatalf("link shop: %v", err)
		}
		return s.ID
	}

	t.Run("истёкший paid-charge — DELETE + новый триал", func(t *testing.T) {
		id := "699201"
		shopID := linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return map[string]any{"paid_till": time.Now().AddDate(0, 0, -10).Format(time.RFC3339)}, nil
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++ // DELETE истёкшего + POST нового триал-charge
			return nil
		}
		until, err := svc.EnsureTrial(ctx, shopID, time.Now())
		if err != nil || until == nil {
			t.Fatalf("EnsureTrial expired-paid = (%v, %v), want until+nil-err", until, err)
		}
		if clientCalls != 2 {
			t.Fatalf("expired-paid must DELETE+POST, clientCalls=%d", clientCalls)
		}
		if d := time.Until(*until); d < 6*24*time.Hour || d > 8*24*time.Hour {
			t.Fatalf("trial_until = %v (~%v), want ~+7д", until, d)
		}
		var flag bool
		if err := pool.QueryRow(ctx, `SELECT trial_used FROM shops WHERE id=$1`, shopID).Scan(&flag); err != nil || !flag {
			t.Fatalf("trial_used after ensure: flag=%v err=%v, want true", flag, err)
		}
	})

	t.Run("живой paid-charge — mark-used без пересоздания", func(t *testing.T) {
		id := "699202"
		shopID := linked(t, id)
		clientCalls := 0
		svc.fetchCharge = func(context.Context, *storage.Shop, *storage.AppInstall) (map[string]any, error) {
			return map[string]any{"paid_till": time.Now().AddDate(0, 1, 0).Format(time.RFC3339)}, nil
		}
		svc.withClient = func(context.Context, *storage.Shop, *storage.AppInstall, func(*insales.InSalesClient) error) error {
			clientCalls++
			return nil
		}
		until, err := svc.EnsureTrial(ctx, shopID, time.Now())
		if err != nil {
			t.Fatalf("EnsureTrial live-paid: %v", err)
		}
		if clientCalls != 0 {
			t.Fatalf("live-paid must not touch InSales, clientCalls=%d", clientCalls)
		}
		if until != nil {
			t.Fatalf("live-paid until = %v, want nil (флаг без нового триала)", until)
		}
		var flag bool
		if err := pool.QueryRow(ctx, `SELECT trial_used FROM shops WHERE id=$1`, shopID).Scan(&flag); err != nil || !flag {
			t.Fatalf("trial_used after ensure: flag=%v err=%v, want true", flag, err)
		}
	})
}
