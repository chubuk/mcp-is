package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/core"
	"github.com/chubuk/mcp-is/internal/integration/insales"
	"github.com/chubuk/mcp-is/internal/storage"
)

// BillingService — управление подпиской магазина: смена тарифа (state machine
// singleton RecurringApplicationCharge), чтение состояния, сброс триала.
// Инвариант: живой charge НИКОГДА не удаляется; add_free_days не вызывается;
// paid_till не сдвигается (переполоса — «в кредит» в том же периоде).
type BillingService struct {
	plans    *storage.PlanRepository
	shops    *storage.ShopRepository
	installs storage.AppInstallRepositoryInterface
	usage    *storage.UsageRepository
	users    *storage.UserRepository // компед-флаг владельца (nil в части тестов)
	aes      *auth.AESCipher
	appKey   string // логин приложения в Basic-auth InSales

	// fetchCharge/getClient переопределяются в тестах (nil = реальный API).
	fetchCharge func(ctx context.Context, shop *storage.Shop, inst *storage.AppInstall) (map[string]any, error)
	withClient  func(ctx context.Context, shop *storage.Shop, inst *storage.AppInstall, fn func(*insales.InSalesClient) error) error
}

func NewBillingService(
	plans *storage.PlanRepository,
	shops *storage.ShopRepository,
	installs storage.AppInstallRepositoryInterface,
	usage *storage.UsageRepository,
	users *storage.UserRepository,
	aes *auth.AESCipher,
	appKey string,
) *BillingService {
	b := &BillingService{plans: plans, shops: shops, installs: installs, usage: usage, users: users, aes: aes, appKey: appKey}
	b.fetchCharge = b.realFetchCharge
	b.withClient = b.realWithClient
	return b
}

// billingExempt — владелец магазина освобождён от оплаты (users.billing_exempt).
// Ошибка/nil-repo → false (gate применяется как обычно).
func (s *BillingService) billingExempt(ctx context.Context, userID string) bool {
	if s.users == nil || userID == "" {
		return false
	}
	u, err := s.users.GetByID(userID)
	return err == nil && u.BillingExempt
}

func (s *BillingService) realWithClient(ctx context.Context, shop *storage.Shop, inst *storage.AppInstall, fn func(*insales.InSalesClient) error) error {
	password, err := s.aes.Decrypt(inst.APIPasswordEncrypted)
	if err != nil {
		return fmt.Errorf("decrypt password: %w", err)
	}
	client, err := insales.NewClient(shop.ShopURL, s.appKey, password)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}
	return fn(client)
}

func (s *BillingService) realFetchCharge(ctx context.Context, shop *storage.Shop, inst *storage.AppInstall) (map[string]any, error) {
	var charge map[string]any
	err := s.realWithClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
		raw, ferr := c.GetRecurringApplicationCharge(ctx, "")
		if ferr != nil {
			return ferr
		}
		charge, _ = raw.(map[string]any)
		return nil
	})
	return charge, err
}

// shopFor loads the shop and its app install (credentials source).
func (s *BillingService) shopFor(shopID string) (*storage.Shop, *storage.AppInstall, error) {
	shop, err := s.shops.GetByID(shopID)
	if err != nil {
		return nil, nil, err
	}
	inst, err := s.installs.GetByShopID(shopID)
	if err != nil {
		return nil, nil, fmt.Errorf("магазин не привязан к приложению InSales: %w", err)
	}
	return shop, inst, nil
}

// chargeState classifies the singleton charge per plan §5.
type chargeState int

const (
	chargeNone    chargeState = iota // charge отсутствует
	chargePending                    // создан, но не подтверждён (paid_till/trial пусты)
	chargeBlocked                    // blocked=true
	chargeLive                       // оплачен или на триале
)

func ClassifyCharge(m map[string]any, now time.Time) chargeState {
	if m == nil {
		return chargeNone
	}
	if blocked, _ := m["blocked"].(bool); blocked {
		return chargeBlocked
	}
	if paidTill, ok := core.ParseInSalesDeadline(str(m["paid_till"])); ok && now.Before(paidTill) {
		return chargeLive
	}
	if trial, ok := core.ParseInSalesDeadline(str(m["trial_expired_at"])); ok && now.Before(trial) {
		return chargeLive
	}
	if _, ok := core.ParseInSalesDeadline(str(m["paid_till"])); ok {
		// paid_till был, но истёк — живой (истёкший) charge, не pending: обновляем PUT'ом
		return chargeLive
	}
	return chargePending
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// paidTillActive — подписка оплачена ПРЯМО СЕЙЧАС (paid_till в будущем).
// В отличие от «paid_till непуст» не считает оплаченным истёкший charge.
func paidTillActive(m map[string]any, now time.Time) bool {
	t, ok := core.ParseInSalesDeadline(str(m["paid_till"]))
	return ok && now.Before(t)
}

// trialDivergence — расхождение запрошенного триала с фактическим (InSales
// переопределяет trial_expired_at для магазинов с историей: состояние
// переживает DELETE). Пустая строка = расхождения нет.
func trialDivergence(requested time.Time, charge map[string]any) string {
	if charge == nil {
		return "no-body"
	}
	actual, ok := core.ParseInSalesDeadline(str(charge["trial_expired_at"]))
	if !ok {
		return "no-date"
	}
	if d := actual.Sub(requested); d > 24*time.Hour || d < -24*time.Hour {
		return "override"
	}
	return ""
}

// ChargeMonthly извлекает сумму charge (JSON number или строка).
func ChargeMonthly(m map[string]any) int {
	if m == nil {
		return 0
	}
	switch v := m["monthly"].(type) {
	case float64:
		return int(v)
	case string:
		var n int
		_, _ = fmt.Sscanf(v, "%d", &n)
		return n
	}
	return 0
}

// SwitchPlan меняет тариф магазина. Возвращает план, итоговый charge и флаг
// immediate (тариф применился сразу — триальный/отсутствующий charge; иначе
// отложен на paid_till через shops.next_plan_id, применит reconcile-воркер).
func (s *BillingService) SwitchPlan(ctx context.Context, shopID, planID string) (*storage.Plan, map[string]any, bool, error) {
	plan, err := s.plans.GetByID(ctx, planID)
	if err != nil {
		return nil, nil, false, err
	}
	if plan.Price <= 0 {
		return nil, nil, false, fmt.Errorf("бесплатный тариф недоступен для перехода")
	}
	shop, inst, err := s.shopFor(shopID)
	if err != nil {
		return nil, nil, false, err
	}
	// Компед-пользователь: без charge вообще (immediate — handler применит SetPlan).
	if s.billingExempt(ctx, shop.UserID) {
		return plan, nil, true, nil
	}

	now := time.Now()
	charge, err := s.fetchCharge(ctx, shop, inst)
	if err != nil {
		return nil, nil, false, fmt.Errorf("не удалось прочитать подписку InSales: %w", err)
	}

	switch ClassifyCharge(charge, now) {
	case chargeNone:
		charge, err = s.createCharge(ctx, shop, inst, plan, false, now)
		return plan, charge, true, err
	case chargePending, chargeBlocked:
		// pending/blocked: DELETE+POST (терять нечего). DELETE может падать — не критично.
		if derr := s.withClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
			return c.DeleteRecurringApplicationCharge(ctx, "")
		}); derr != nil {
			slog.Warn("charge delete failed", "error", derr, "insales_id", inst.InsalesID, "ctx", "switchplan")
		}
		charge, err = s.createCharge(ctx, shop, inst, plan, false, now)
		return plan, charge, true, err
	default: // chargeLive — только PUT, никогда не DELETE
		if ChargeMonthly(charge) == plan.Price {
			return plan, charge, false, nil // цена уже совпадает — только наши записи
		}
		err = s.withClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
			_, uerr := c.UpdateRecurringApplicationCharge(ctx, map[string]any{"monthly": plan.Price})
			return uerr
		})
		if err != nil {
			return nil, nil, false, fmt.Errorf("не удалось изменить сумму подписки InSales: %w", err)
		}
		// Триальный charge: paid цены ещё нет — новый тариф целиком сразу.
		immediate := str(charge["paid_till"]) == ""
		return plan, charge, immediate, nil
	}
}

func (s *BillingService) createCharge(ctx context.Context, shop *storage.Shop, inst *storage.AppInstall, plan *storage.Plan, trial bool, now time.Time) (map[string]any, error) {
	// Клиент сам оборачивает body в recurring_application_charge (crudCreate) —
	// передаём плоский payload, иначе двойная обёртка и 422 «monthly не является числом».
	body := map[string]any{"monthly": plan.Price}
	if trial {
		body["trial_expired_at"] = now.AddDate(0, 0, 7).Format(time.RFC3339)
	}
	var charge map[string]any
	err := s.withClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
		raw, cerr := c.CreateRecurringApplicationCharge(ctx, body)
		if cerr != nil {
			return cerr
		}
		charge, _ = raw.(map[string]any)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("не удалось создать подписку InSales: %w", err)
	}
	return charge, nil
}

// EnsureTrial при линке/входе: магазин без триала получает charge с trial 7 дней
// (monthly — цена его текущего плана), флаг фиксируется в shops и app_installs
// (переживает uninstall). Повторный триал того же insales_id не выдаётся никогда
// (сброс — только админом).
func (s *BillingService) EnsureTrial(ctx context.Context, shopID string, now time.Time) (*time.Time, error) {
	shop, inst, err := s.shopFor(shopID)
	if err != nil {
		return nil, err
	}
	if shop.TrialUsed {
		return shop.TrialUntil, nil
	}
	// Компед-пользователь: триал-charge не создаётся (нет реальных денег);
	// trial_used не трогаем — после снятия флага триал отработает как у всех.
	if s.billingExempt(ctx, shop.UserID) {
		return shop.TrialUntil, nil
	}
	plan, err := s.planFor(ctx, shop)
	if err != nil {
		return nil, err
	}
	charge, err := s.fetchCharge(ctx, shop, inst)
	if err != nil {
		return nil, err
	}
	// Уже есть живой paid charge (paid_till в будущем) — фиксируем только флаг.
	// Истёкший charge периодом не является: DELETE + новый триал (ветка ниже).
	if ClassifyCharge(charge, now) == chargeLive && paidTillActive(charge, now) {
		if err := s.markTrialUsed(ctx, shop.ID, inst.InsalesID, shop.TrialUntil); err != nil {
			return nil, err
		}
		return shop.TrialUntil, nil
	}
	// Pending/none/blocked: пересоздаём с триалом.
	if charge != nil {
		if derr := s.withClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
			return c.DeleteRecurringApplicationCharge(ctx, "")
		}); derr != nil {
			slog.Warn("charge delete failed", "error", derr, "insales_id", inst.InsalesID, "ctx", "ensuretrial")
		}
	}
	until := now.AddDate(0, 0, 7)
	if _, err := s.createCharge(ctx, shop, inst, plan, true, now); err != nil {
		return nil, err
	}
	// InSales может не применить наш trial_expired_at (пер-магазинное состояние
	// переживает DELETE) — логируем фактические даты returned charge.
	charge, ferr := s.fetchCharge(ctx, shop, inst)
	slog.Info("trial charge created", "insales_id", inst.InsalesID, "until", until,
		"charge_monthly", ChargeMonthly(charge), "charge_paid_till", str(charge["paid_till"]),
		"charge_trial_expired_at", str(charge["trial_expired_at"]))
	if reason := trialDivergence(until, charge); reason != "" {
		slog.Warn("trial override by InSales", "insales_id", inst.InsalesID, "reason", reason,
			"requested", until.Format(time.RFC3339), "actual", str(charge["trial_expired_at"]))
	}
	if ferr != nil {
		slog.Warn("trial charge re-fetch failed", "error", ferr, "insales_id", inst.InsalesID)
	}
	if err := s.markTrialUsed(ctx, shop.ID, inst.InsalesID, &until); err != nil {
		return nil, err
	}
	return &until, nil
}

// planFor — текущий план магазина или дефолтный (NULL plan_id).
func (s *BillingService) planFor(ctx context.Context, shop *storage.Shop) (*storage.Plan, error) {
	if shop.PlanID != "" {
		if p, err := s.plans.GetByID(ctx, shop.PlanID); err == nil {
			return p, nil
		}
	}
	return s.plans.Default(ctx)
}

func (s *BillingService) markTrialUsed(ctx context.Context, shopID, insalesID string, until *time.Time) error {
	if err := s.shops.SetTrial(ctx, shopID, true, until); err != nil {
		return err
	}
	return s.shops.MirrorTrialUsed(ctx, insalesID, true)
}

// ResetTrial (admin): чистит наш флаг и DELETE только pending/trial-charge.
// Активный платный/триальный период (paid_till в будущем) не трогается —
// оплаченные дни защищены инвариантом плана; истёкший paid_till периодом
// не является (DELETE + сброс). Состояние подписки неизвестно (ошибка чтения
// charge, магазин не найден или установка не привязана) — fail-closed: отказ
// без мутации, иначе guard «магазин не оплачен» молча превращается в
// «разрешено» и флаги стираются при живом paid-charge. Отсутствующий/
// pending/blocked charge — intended сброс (повторный триал на неоплаченном
// магазине).
func (s *BillingService) ResetTrial(ctx context.Context, insalesID string) error {
	inst, err := s.installs.GetByInsalesID(insalesID)
	if err != nil {
		return fmt.Errorf("установка не найдена: %w", err)
	}
	if inst.ShopID == "" {
		return fmt.Errorf("установка не привязана к магазину: подписку InSales проверить нельзя")
	}
	shop, err := s.shops.GetByID(inst.ShopID)
	if err != nil {
		return fmt.Errorf("магазин не найден: %w", err)
	}
	charge, ferr := s.fetchCharge(ctx, shop, inst)
	if ferr != nil {
		return fmt.Errorf("не удалось прочитать подписку InSales: %w", ferr)
	}
	if ClassifyCharge(charge, time.Now()) == chargeLive && paidTillActive(charge, time.Now()) {
		return fmt.Errorf("магазин в активном платном/триальном периоде: сброс триала недоступен до его окончания")
	}
	if charge != nil {
		if derr := s.withClient(ctx, shop, inst, func(c *insales.InSalesClient) error {
			return c.DeleteRecurringApplicationCharge(ctx, "")
		}); derr != nil {
			slog.Warn("charge delete failed", "error", derr, "insales_id", insalesID, "ctx", "resettrial")
		}
	}
	return s.shops.TrialReset(ctx, insalesID)
}

// ShopPlanInfo — агрегат для API/SPA: тариф, отложенный переход, usage, переполоса, триал.
type ShopPlanInfo struct {
	Plan        *storage.Plan
	NextPlan    *storage.Plan
	TrialUsed   bool
	TrialUntil  *time.Time
	OverageUsed string
	CleanMonths int
	Used        int64
	Month       string
}

func (s *BillingService) ShopPlanInfo(ctx context.Context, shopID string) (*ShopPlanInfo, error) {
	shop, err := s.shops.GetByID(shopID)
	if err != nil {
		return nil, err
	}
	info := &ShopPlanInfo{
		TrialUsed:   shop.TrialUsed,
		TrialUntil:  shop.TrialUntil,
		OverageUsed: shop.OverageUsed,
		CleanMonths: shop.CleanMonths,
		Month:       core.CurrentMonth(time.Now()),
	}
	if shop.PlanID != "" {
		info.Plan, _ = s.plans.GetByID(ctx, shop.PlanID)
	}
	if info.Plan == nil {
		info.Plan, err = s.plans.Default(ctx)
		if err != nil {
			return nil, err
		}
	}
	if shop.NextPlanID != "" {
		info.NextPlan, _ = s.plans.GetByID(ctx, shop.NextPlanID)
	}
	inst, err := s.installs.GetByShopID(shopID)
	if err == nil && s.usage != nil {
		info.Used, _ = s.usage.Get(ctx, inst.InsalesID, info.Month)
	}
	return info, nil
}
