package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Plan struct {
	ID           string
	Name         string
	Price        int    // ₽/мес; 0 = billing отключён
	MonthlyLimit int    // 0 = безлимит
	MaxAIKeys    int    // лимит ИИ-ключей магазина; 0 = безлимит
	PDNLock      bool   // ПДн-защита включена принудительно (тумблер магазина заблокирован)
	AllowedTools string // CSV тулов; '' = все; токены group:/class: см. mcp.PlanAllowsTool
	IsDefault    bool
	SortOrder    int
	CreatedAt    string
	UpdatedAt    string
}

type PlanRepository struct {
	db *pgxpool.Pool
}

func NewPlanRepository(db *pgxpool.Pool) *PlanRepository {
	return &PlanRepository{db: db}
}

const planCols = `id, name, price, monthly_limit, max_ai_keys, pdn_lock, allowed_tools, is_default, sort_order, created_at::text, updated_at::text`

func scanPlan(row pgxRow) (*Plan, error) {
	var p Plan
	if err := row.Scan(&p.ID, &p.Name, &p.Price, &p.MonthlyLimit, &p.MaxAIKeys, &p.PDNLock, &p.AllowedTools, &p.IsDefault, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

// pgxRow covers both *pgx.Row and pgx.Rows for scanPlan.
type pgxRow interface{ Scan(dest ...any) error }

func (r *PlanRepository) GetByID(ctx context.Context, id string) (*Plan, error) {
	p, err := scanPlan(r.db.QueryRow(ctx,
		`SELECT `+planCols+` FROM plans WHERE id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("plan not found: %w", err)
	}
	return p, nil
}

func (r *PlanRepository) Default(ctx context.Context) (*Plan, error) {
	p, err := scanPlan(r.db.QueryRow(ctx,
		`SELECT `+planCols+` FROM plans WHERE is_default ORDER BY sort_order LIMIT 1`))
	if err != nil {
		return nil, fmt.Errorf("default plan not found: %w", err)
	}
	return p, nil
}

func (r *PlanRepository) List(ctx context.Context) ([]Plan, error) {
	rows, err := r.db.Query(ctx, `SELECT `+planCols+` FROM plans ORDER BY sort_order, created_at`)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PlanRepository) Create(ctx context.Context, p *Plan) (*Plan, error) {
	created, err := scanPlan(r.db.QueryRow(ctx,
		`INSERT INTO plans (name, price, monthly_limit, max_ai_keys, pdn_lock, allowed_tools, is_default, sort_order)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+planCols,
		p.Name, p.Price, p.MonthlyLimit, p.MaxAIKeys, p.PDNLock, p.AllowedTools, p.IsDefault, p.SortOrder))
	if err != nil {
		return nil, fmt.Errorf("create plan: %w", err)
	}
	return created, nil
}

// EnsureSingleDefault keeps exactly one default plan (resets the others).
func (r *PlanRepository) EnsureSingleDefault(ctx context.Context, planID string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE plans SET is_default = (id = $1), updated_at = NOW() WHERE is_default OR id = $1`, planID)
	if err != nil {
		return fmt.Errorf("set default plan: %w", err)
	}
	return nil
}

func (r *PlanRepository) Update(ctx context.Context, id string, p *Plan) (*Plan, error) {
	updated, err := scanPlan(r.db.QueryRow(ctx,
		`UPDATE plans SET name=$2, price=$3, monthly_limit=$4, max_ai_keys=$5, pdn_lock=$6, allowed_tools=$7, is_default=$8, sort_order=$9, updated_at=NOW()
		 WHERE id=$1 RETURNING `+planCols,
		id, p.Name, p.Price, p.MonthlyLimit, p.MaxAIKeys, p.PDNLock, p.AllowedTools, p.IsDefault, p.SortOrder))
	if err != nil {
		return nil, fmt.Errorf("update plan: %w", err)
	}
	return updated, nil
}

// Delete removes a plan unless referenced by shops or marked default.
func (r *PlanRepository) Delete(ctx context.Context, id string) error {
	var refs int
	if err := r.db.QueryRow(ctx,
		`SELECT (SELECT COUNT(*) FROM shops WHERE plan_id=$1 OR next_plan_id=$1)`, id,
	).Scan(&refs); err != nil {
		return fmt.Errorf("plan refs: %w", err)
	}
	if refs > 0 {
		return ErrPlanInUse
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM plans WHERE id=$1 AND NOT is_default`, id)
	if err != nil {
		return fmt.Errorf("delete plan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete plan: not found or default")
	}
	return nil
}

// SeedDefaults seeds the starter tariff grid only when the table is empty
// (DO NOTHING on conflict — admin edits survive restarts). legacyPrice seeds
// the default plan's price so the pre-plans BILLING_MONTHLY value survives.
// Backfills plan_id for shops without one.
func (r *PlanRepository) SeedDefaults(ctx context.Context, legacyPrice int) error {
	var n int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM plans`).Scan(&n); err != nil {
		return fmt.Errorf("count plans: %w", err)
	}
	if n == 0 {
		for i, p := range []Plan{
			// Дешевле «+1 ключ API» в InSales (1299 ₽/мес) — ценовое преимущество Старта.
			// Старт: чтение всего + запись товаров/заказов/клиентов, без delete; ПДн-замок.
			{Name: "Старт", Price: 990, MonthlyLimit: 3000, MaxAIKeys: 3, PDNLock: true,
				AllowedTools: "class:read,group:catalog:write,group:orders:write,group:clients:write",
				SortOrder:    1, IsDefault: true},
			// Профи: всё кроме admin-групп (склады/файлы/домены/настройки/задачи) и интеграций.
			{Name: "Профи", Price: 2490, MonthlyLimit: 10000, MaxAIKeys: 10,
				AllowedTools: "group:catalog,group:seo,group:properties,group:categories_collections,group:orders,group:clients,group:blog,group:pages,group:menus_nav,group:reviews,group:discounts,group:delivery_payments",
				SortOrder:    2},
			{Name: "Безлимит", Price: 4990, MonthlyLimit: 0, SortOrder: 3},
		} {
			if i == 0 && legacyPrice > 0 {
				p.Price = legacyPrice
			}
			if _, err := r.Create(ctx, &p); err != nil {
				return err
			}
		}
		def, err := r.Default(ctx)
		if err != nil {
			return err
		}
		if err := r.EnsureSingleDefault(ctx, def.ID); err != nil {
			return err
		}
	}
	if _, err := r.db.Exec(ctx,
		`UPDATE shops SET plan_id = (SELECT id FROM plans WHERE is_default ORDER BY sort_order LIMIT 1)
		 WHERE plan_id IS NULL`); err != nil {
		return fmt.Errorf("backfill plan_id: %w", err)
	}
	return nil
}

// planColsP — planCols с алиасом p для JOIN-запросов (created_at/updated_at есть и в shops).
const planColsP = `p.id, p.name, p.price, p.monthly_limit, p.max_ai_keys, p.pdn_lock, p.allowed_tools, p.is_default, p.sort_order, p.created_at::text, p.updated_at::text`

// PlanForShop возвращает тариф магазина (plan_id или дефолтный); shopID == "" —
// дефолтный тариф (для магазина, которого ещё нет). Та же COALESCE-семантика, что в authSelectSQL.
func (r *PlanRepository) PlanForShop(ctx context.Context, shopID string) (*Plan, error) {
	if shopID != "" {
		p, err := scanPlan(r.db.QueryRow(ctx,
			`SELECT `+planColsP+` FROM plans p JOIN shops s ON s.plan_id = p.id WHERE s.id = $1`, shopID))
		if err == nil {
			return p, nil
		}
		// shop без plan_id → дефолтный (как COALESCE в authSelectSQL)
	}
	p, err := scanPlan(r.db.QueryRow(ctx,
		`SELECT `+planCols+` FROM plans WHERE is_default ORDER BY sort_order LIMIT 1`))
	if err != nil {
		return nil, fmt.Errorf("plan for shop: %w", err)
	}
	return p, nil
}

// PDNLockByUser — карта shop_id → pdn_lock тарифа (для бейджа/блокировки тумблера в SPA-списке).
func (r *PlanRepository) PDNLockByUser(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := r.db.Query(ctx,
		`SELECT s.id, COALESCE(p.pdn_lock,false) FROM shops s
		 LEFT JOIN plans p ON p.id = COALESCE(s.plan_id, (SELECT id FROM plans WHERE is_default ORDER BY sort_order LIMIT 1))
		 WHERE s.user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("pdn lock by user: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		var lock bool
		if err := rows.Scan(&id, &lock); err != nil {
			return nil, fmt.Errorf("scan pdn lock: %w", err)
		}
		out[id] = lock
	}
	return out, rows.Err()
}

// --- shop plan state ---

func (r *ShopRepository) SetPlan(ctx context.Context, shopID, planID string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE shops SET plan_id=$2, billing_checked_at=NULL, updated_at=NOW() WHERE id=$1`,
		shopID, planID)
	if err != nil {
		return fmt.Errorf("set shop plan: %w", err)
	}
	return nil
}

// SetNextPlan defers a plan switch to paid_till (reconcile worker applies it).
func (r *ShopRepository) SetNextPlan(ctx context.Context, shopID, planID string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE shops SET next_plan_id=$2, updated_at=NOW() WHERE id=$1`, shopID, planID)
	if err != nil {
		return fmt.Errorf("set shop next plan: %w", err)
	}
	return nil
}

// ApplyNextPlans flips deferred switches whose paid_till has passed.
func (r *ShopRepository) ApplyNextPlans(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE shops SET plan_id = next_plan_id, next_plan_id = NULL, billing_checked_at=NULL, updated_at=$1
		 WHERE next_plan_id IS NOT NULL AND billing_until IS NOT NULL AND billing_until <= $2`,
		now, now)
	if err != nil {
		return 0, fmt.Errorf("apply next plans: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *ShopRepository) SetTrial(ctx context.Context, shopID string, used bool, until *time.Time) error {
	_, err := r.db.Exec(ctx,
		`UPDATE shops SET trial_used=$2, trial_until=$3, updated_at=NOW() WHERE id=$1`,
		shopID, used, until)
	if err != nil {
		return fmt.Errorf("set shop trial: %w", err)
	}
	return nil
}

// MirrorTrialUsed copies trial_used to app_installs (durable anchor surviving uninstall).
func (r *ShopRepository) MirrorTrialUsed(ctx context.Context, insalesID string, used bool) error {
	_, err := r.db.Exec(ctx,
		`UPDATE app_installs SET trial_used=$2, updated_at=NOW() WHERE insales_id=$1`, insalesID, used)
	if err != nil {
		return fmt.Errorf("mirror trial used: %w", err)
	}
	return nil
}

// OverageState holds the per-shop soft-limit state (also mirrored to app_installs).
type OverageState struct {
	OverageUsed string // 'YYYY-MM' when the shop last crossed its base limit
	CleanMonths int
}

// MarkOverageUsed records overage use for the month (idempotent per month).
func (r *ShopRepository) MarkOverageUsed(ctx context.Context, shopID, insalesID, month string) error {
	if _, err := r.db.Exec(ctx,
		`UPDATE shops SET overage_used=$2, clean_months=0, updated_at=NOW() WHERE id=$1 AND overage_used <> $2`,
		shopID, month); err != nil {
		return fmt.Errorf("mark overage used (shops): %w", err)
	}
	if _, err := r.db.Exec(ctx,
		`UPDATE app_installs SET overage_used=$2, clean_months=0, updated_at=NOW() WHERE insales_id=$1 AND overage_used <> $2`,
		insalesID, month); err != nil {
		return fmt.Errorf("mark overage used (app_installs): %w", err)
	}
	return nil
}

// SetOverageState writes overage/clean-months to shops and mirrors to app_installs (rollover).
func (r *ShopRepository) SetOverageState(ctx context.Context, shopID, insalesID string, st OverageState) error {
	if _, err := r.db.Exec(ctx,
		`UPDATE shops SET overage_used=$2, clean_months=$3, updated_at=NOW() WHERE id=$1`,
		shopID, st.OverageUsed, st.CleanMonths); err != nil {
		return fmt.Errorf("set overage state (shops): %w", err)
	}
	if _, err := r.db.Exec(ctx,
		`UPDATE app_installs SET overage_used=$2, clean_months=$3, updated_at=NOW() WHERE insales_id=$1`,
		insalesID, st.OverageUsed, st.CleanMonths); err != nil {
		return fmt.Errorf("set overage state (app_installs): %w", err)
	}
	return nil
}

// TrialReset clears the trial flag on the durable install row and its live shop copy.
func (r *ShopRepository) TrialReset(ctx context.Context, insalesID string) error {
	if _, err := r.db.Exec(ctx,
		`UPDATE app_installs SET trial_used=FALSE, updated_at=NOW() WHERE insales_id=$1`, insalesID); err != nil {
		return fmt.Errorf("trial reset (app_installs): %w", err)
	}
	if _, err := r.db.Exec(ctx,
		`UPDATE shops SET trial_used=FALSE, trial_until=NULL, updated_at=NOW()
		 WHERE id = (SELECT shop_id FROM app_installs WHERE insales_id=$1)`, insalesID); err != nil {
		return fmt.Errorf("trial reset (shops): %w", err)
	}
	return nil
}

// --- usage counters ---

type UsageRepository struct {
	db *pgxpool.Pool
}

func NewUsageRepository(db *pgxpool.Pool) *UsageRepository {
	return &UsageRepository{db: db}
}

func (r *UsageRepository) Get(ctx context.Context, insalesID, month string) (int64, error) {
	var calls int64
	err := r.db.QueryRow(ctx,
		`SELECT calls FROM usage_counters WHERE insales_id=$1 AND month=$2`, insalesID, month,
	).Scan(&calls)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil // no row yet
	}
	if err != nil {
		return 0, fmt.Errorf("usage get: %w", err)
	}
	return calls, nil
}

type UsageDelta struct {
	InsalesID  string
	Calls      int64
	ShopID     string
	OverageUse bool // crossed the base limit this period
	Month      string
}

// BulkIncr flushes buffered increments; shops.overage_used flags ride along in a
// second statement (only for deltas whose shop_id is a real UUID).
func (r *UsageRepository) BulkIncr(ctx context.Context, deltas []UsageDelta) error {
	if len(deltas) == 0 {
		return nil
	}
	ids := make([]string, len(deltas))
	calls := make([]int64, len(deltas))
	months := make([]string, len(deltas))
	for i, d := range deltas {
		ids[i], calls[i], months[i] = d.InsalesID, d.Calls, d.Month
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO usage_counters (insales_id, month, calls)
		SELECT id, month, c FROM unnest($1::text[], $2::bigint[], $3::text[]) AS t(id, c, month)
		ON CONFLICT (insales_id, month) DO UPDATE SET calls = usage_counters.calls + EXCLUDED.calls`,
		ids, calls, months); err != nil {
		return fmt.Errorf("usage bulk incr: %w", err)
	}

	var shopIDs, overMonths []string
	for _, d := range deltas {
		if d.OverageUse && len(d.ShopID) == 36 { // UUID only — personal ids skipped
			shopIDs = append(shopIDs, d.ShopID)
			overMonths = append(overMonths, d.Month)
		}
	}
	if len(shopIDs) == 0 {
		return nil
	}
	if _, err := r.db.Exec(ctx, `
		UPDATE shops SET overage_used = t.month, clean_months = 0, updated_at = NOW()
		FROM unnest($1::uuid[], $2::text[]) AS t(shop_id, month)
		WHERE shops.id = t.shop_id AND shops.overage_used <> t.month`,
		shopIDs, overMonths); err != nil {
		return fmt.Errorf("usage overage flush: %w", err)
	}
	return nil
}

func (r *UsageRepository) Cleanup(ctx context.Context, beforeMonth string) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM usage_counters WHERE month < $1`, beforeMonth)
	if err != nil {
		return 0, fmt.Errorf("usage cleanup: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ErrPlanInUse — план нельзя удалить: на него ссылаются магазины.
var ErrPlanInUse = fmt.Errorf("plan is assigned to shops and cannot be deleted")
