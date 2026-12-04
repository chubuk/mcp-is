package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/core"
	"github.com/chubuk/mcp-is/internal/integration/insales"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reconciler — фоновый воркер ежедневной сверки подписок (масштаб: тысячи магазинов):
// никогда не проверяет InSales per-request; порциями по batch магазинов раз в
// interval (~36k проверок/сутки при 50×2мин ≈ 0.4 req/s при лимите 500/shop/5мин).
// Там же: применение next_plan_id при paid_till, rollover переполосы, чистка счётчиков.
type Reconciler struct {
	pool     *pgxpool.Pool
	shops    *storage.ShopRepository
	plans    *storage.PlanRepository
	usage    *storage.UsageRepository
	aes      *auth.AESCipher
	batch    int
	interval time.Duration

	mu           sync.Mutex
	lastRollover string
}

func NewReconciler(pool *pgxpool.Pool, shops *storage.ShopRepository, plans *storage.PlanRepository, usage *storage.UsageRepository, aes *auth.AESCipher, batch int, interval time.Duration) *Reconciler {
	return &Reconciler{pool: pool, shops: shops, plans: plans, usage: usage, aes: aes, batch: batch, interval: interval}
}

// Run блокируется до отмены ctx (вызывается из main в goroutine).
func (r *Reconciler) Run(ctx context.Context) {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.tick(ctx)
		}
	}
}

func (r *Reconciler) tick(ctx context.Context) {
	now := time.Now()
	r.applyNextPlans(ctx, now)
	r.rolloverIfMonthChanged(ctx, now)
	r.cleanupCounters(ctx, now)
	r.reconcileStale(ctx, now)
}

// applyNextPlans — отложенные переходы тарифа: ровно в момент paid_till.
func (r *Reconciler) applyNextPlans(ctx context.Context, now time.Time) {
	n, err := r.shops.ApplyNextPlans(ctx, now)
	if err != nil {
		slog.Warn("reconcile: apply next plans", "error", err)
	} else if n > 0 {
		slog.Info("reconcile: applied deferred plan switches", "count", n)
	}
}

// rolloverIfMonthChanged — раз в месяц: зафиксировать перерасход, начислить чистые месяцы.
func (r *Reconciler) rolloverIfMonthChanged(ctx context.Context, now time.Time) {
	month := core.CurrentMonth(now)
	r.mu.Lock()
	if r.lastRollover == month {
		r.mu.Unlock()
		return
	}
	r.lastRollover = month
	r.mu.Unlock()

	last := core.CurrentMonth(now.AddDate(0, -1, 0))
	rows, err := r.pool.Query(ctx, `
		SELECT ai.insales_id, s.id, COALESCE(s.overage_used,''), COALESCE(s.clean_months,0),
		       COALESCE(p.monthly_limit,0), s.billing_status, s.billing_until, u.calls,
		       COALESCE(usr.billing_exempt,false)
		 FROM usage_counters u
		 JOIN app_installs ai ON ai.insales_id = u.insales_id AND ai.status='installed'
		 JOIN shops s ON s.id = ai.shop_id
		 LEFT JOIN plans p ON p.id = s.plan_id
		 LEFT JOIN users usr ON usr.id = s.user_id
		 WHERE u.month = $1`, last)
	if err != nil {
		slog.Warn("reconcile: rollover query", "error", err)
		return
	}
	defer rows.Close()
	updated := 0
	for rows.Next() {
		var insalesID, shopID, overageUsed, billingStatus string
		var cleanMonths, limit, calls int64
		var billingUntil *time.Time
		var billingExempt bool
		if err := rows.Scan(&insalesID, &shopID, &overageUsed, &cleanMonths, &limit, &billingStatus, &billingUntil, &calls, &billingExempt); err != nil {
			slog.Warn("reconcile: rollover scan", "error", err)
			continue
		}
		// Компед: оплата не требуется — чистый месяц начисляется как при исправной оплате.
		billingOK := billingExempt || (billingStatus == core.BillingActive && (billingUntil == nil || billingUntil.After(monthStart(last))))
		used, clean := core.RolloverOverage(core.RolloverInput{
			OverageUsed: overageUsed, CleanMonths: int(cleanMonths),
			LastMonthUsage: calls, Limit: limit, BillingOK: billingOK,
		}, last)
		if err := r.shops.SetOverageState(ctx, shopID, insalesID, storage.OverageState{OverageUsed: used, CleanMonths: clean}); err != nil {
			slog.Warn("reconcile: rollover update", "error", err, "shop_id", shopID)
			continue
		}
		updated++
	}
	if err := rows.Err(); err != nil {
		slog.Warn("reconcile: rollover rows", "error", err)
	}
	if updated > 0 {
		slog.Info("reconcile: overage rollover", "shops", updated, "for_month", last)
	}
}

func monthStart(ym string) time.Time {
	t, _ := time.ParseInLocation("2006-01", ym, time.FixedZone("MSK", 3*3600))
	return t
}

func (r *Reconciler) cleanupCounters(ctx context.Context, now time.Time) {
	before := core.CurrentMonth(now.AddDate(0, -2, 0))
	if n, err := r.usage.Cleanup(ctx, before); err != nil {
		slog.Warn("reconcile: usage cleanup", "error", err)
	} else if n > 0 {
		slog.Info("reconcile: usage counters cleaned", "count", n, "before", before)
	}
}

// reconcileStale — порционная проверка подписок в InSales: гарантирует суточную
// правду даже для магазинов, которые не логинятся (ленивый TTL покрывает активных).
func (r *Reconciler) reconcileStale(ctx context.Context, now time.Time) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.shop_url, s.api_key_id, s.api_password_encrypted
		 FROM shops s
		 WHERE EXISTS (SELECT 1 FROM app_installs ai WHERE ai.shop_id = s.id AND ai.status='installed')
		   AND NOT EXISTS (SELECT 1 FROM users usr WHERE usr.id = s.user_id AND usr.billing_exempt)
		   AND (s.billing_checked_at IS NULL OR s.billing_checked_at < $1)
		 ORDER BY s.billing_checked_at NULLS FIRST
		 LIMIT $2`, now.Add(-20*time.Hour), r.batch)
	if err != nil {
		slog.Warn("reconcile: stale query", "error", err)
		return
	}
	type item struct {
		id, url, keyID, encPass string
	}
	var batch []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.url, &it.keyID, &it.encPass); err != nil {
			slog.Warn("reconcile: stale scan", "error", err)
			continue
		}
		batch = append(batch, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		slog.Warn("reconcile: stale rows", "error", err)
	}
	if len(batch) == 0 {
		return
	}

	sem := make(chan struct{}, 5) // ≤5 конкурентных обращений к InSales
	var wg sync.WaitGroup
	for _, it := range batch {
		wg.Add(1)
		go func(it item) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r.reconcileOne(ctx, it.id, it.url, it.keyID, it.encPass, now)
		}(it)
	}
	wg.Wait()
}

func (r *Reconciler) reconcileOne(ctx context.Context, shopID, shopURL, keyID, encPass string, now time.Time) {
	password, err := r.aes.Decrypt(encPass)
	if err != nil {
		slog.Warn("reconcile: decrypt", "error", err, "shop_id", shopID)
		return
	}
	client, err := insales.NewClient(shopURL, keyID, password)
	if err != nil {
		slog.Warn("reconcile: client", "error", err, "shop_id", shopID)
		return
	}
	raw, err := client.GetRecurringApplicationCharge(ctx, "")
	if err != nil {
		// fail-open как в ленивом gate: touch checked_at (ретрай через TTL)
		_ = r.shops.UpdateBillingStatus(shopID, core.BillingUnknown, nil, "")
		return
	}
	charge, _ := raw.(map[string]any)
	status, until, payURL := core.MapCharge(charge, now)
	if err := r.shops.UpdateBillingStatus(shopID, status, until, payURL); err != nil {
		slog.Warn("reconcile: persist", "error", err, "shop_id", shopID)
		return
	}
	// Сумма charge для списка расхождений админа (charge.monthly ≠ план → подсказка).
	if m := ChargeMonthly(charge); m > 0 {
		_ = r.shops.UpdateChargeMonthly(shopID, m)
	}
}
