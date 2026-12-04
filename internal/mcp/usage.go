package mcp

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/core"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// usageService — глобальная точка подсчёта вызовов (set via SetUsageService).
// nil = биллинг вызовов отключён (персональный режим без тарифов).
var usageService *UsageService

// SetUsageService подключает счётчик вызовов (вызывается из main после создания сервиса).
func SetUsageService(u *UsageService) { usageService = u }

// UsageService — батч-счётчик вызовов инструментов на месяц (ключ insales_id).
// Hot path: один mutex-инкремент, БД не трогается. Флаш одним bulk-upsert каждые
// flushInterval или по требованию (month rollover). Один инстанс сервера —
// in-memory буфер допустим (при горизонтальном масштабировании — Redis/БД).
type UsageService struct {
	repo usageStore

	mu       sync.Mutex
	month    string
	buf      map[string]int64          // insalesID -> некоммитнутые вызовы
	crossed  map[string]bool           // insalesID -> перешли базовый лимит (для shops.overage_used)
	shopIDs  map[string]string         // insalesID -> shopID
	baseline map[string]*usageBaseline // insalesID -> usage месяца (загружен из БД)
	stop     chan struct{}
	wake     chan struct{}
	done     chan struct{}
}

// usageStore — хранилище счётчиков (*storage.UsageRepository удовлетворяет структурно).
type usageStore interface {
	Get(ctx context.Context, insalesID, month string) (int64, error)
	BulkIncr(ctx context.Context, deltas []storage.UsageDelta) error
}

type usageBaseline struct {
	loaded bool
	value  int64
}

const (
	flushInterval  = 10 * time.Second
	flushThreshold = 1000 // записей в буфере — будим флашер раньше тикера
)

func NewUsageService(repo usageStore) *UsageService {
	u := &UsageService{
		repo:     repo,
		month:    core.CurrentMonth(time.Now()),
		buf:      map[string]int64{},
		crossed:  map[string]bool{},
		shopIDs:  map[string]string{},
		baseline: map[string]*usageBaseline{},
		stop:     make(chan struct{}),
		wake:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	go u.flusher()
	return u
}

// Used возвращает вызовы магазина за текущий месяц (persisted + buffered).
// Загрузка из БД — один раз на (insales_id, месяц); дальше только память.
func (u *UsageService) Used(insalesID string) int64 {
	if u == nil || insalesID == "" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.rolloverLocked(time.Now())
	b := u.baseline[insalesID]
	if b == nil {
		b = &usageBaseline{}
		u.baseline[insalesID] = b
	}
	if !b.loaded {
		v, err := u.repo.Get(context.Background(), insalesID, u.month)
		if err != nil {
			slog.Warn("usage get", "error", err, "insales_id", insalesID)
		}
		b.value, b.loaded = v, true
	}
	return b.value + u.buf[insalesID]
}

// Incr учитывает один вызов инструмента. crossed — вызов перешёл базовый лимит
// (записывается в shops.overage_used при флаше; следствие — только следующий период).
func (u *UsageService) Incr(insalesID, shopID string, crossed bool) {
	if u == nil || insalesID == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.rolloverLocked(time.Now())
	u.buf[insalesID]++
	if shopID != "" {
		u.shopIDs[insalesID] = shopID
	}
	if crossed {
		u.crossed[insalesID] = true
	}
	if len(u.buf) >= flushThreshold {
		select {
		case u.wake <- struct{}{}:
		default:
		}
	}
}

func (u *UsageService) flusher() {
	defer close(u.done)
	t := time.NewTicker(flushInterval)
	defer t.Stop()
	for {
		select {
		case <-u.stop:
			u.flush()
			return
		case <-t.C:
			u.flush()
		case <-u.wake:
			u.flush()
		}
	}
}

func (u *UsageService) Stop() {
	if u == nil {
		return
	}
	close(u.stop)
	<-u.done
}

// flush: единственный владелец записи (single owner) — тикер/wake-up/Stop сходятся здесь.
func (u *UsageService) flush() {
	u.mu.Lock()
	if len(u.buf) == 0 {
		u.mu.Unlock()
		return
	}
	now := time.Now()
	month := core.CurrentMonth(now)
	deltas := make([]storage.UsageDelta, 0, len(u.buf))
	for id, n := range u.buf {
		deltas = append(deltas, storage.UsageDelta{
			InsalesID:  id,
			Calls:      n,
			ShopID:     u.shopIDs[id],
			OverageUse: u.crossed[id],
			Month:      month,
		})
		b := u.baseline[id]
		if b != nil && b.loaded {
			b.value += n // буфер закоммичен в baseline — инкременты продолжают поверх
		}
	}
	u.buf = map[string]int64{}
	u.crossed = map[string]bool{}
	if month != u.month {
		// Новый месяц: baseline обнуляется (счётчик месяца стартует с нуля).
		u.month = month
		u.baseline = map[string]*usageBaseline{}
	}
	u.mu.Unlock()

	ctx := context.Background()
	if err := u.repo.BulkIncr(ctx, deltas); err != nil {
		slog.Error("usage flush", "error", err, "entries", len(deltas))
	}
}

// rolloverLocked сбрасывает in-memory месяц при смене месяца между вызовами
// (flush мог ещё не пройти) — cached baseline прошлого месяца не должен утекать.
func (u *UsageService) rolloverLocked(now time.Time) {
	m := core.CurrentMonth(now)
	if m != u.month {
		u.month = m
		u.buf = map[string]int64{}
		u.crossed = map[string]bool{}
		u.baseline = map[string]*usageBaseline{}
	}
}

// usageMiddleware — серверный ToolHandlerMiddleware: quota-gate + подсчёт.
// Правило плана: счёт только вызовов, которые пройдут billing-gate. Строго
// «после gate» посчитать нельзя (gate внутри GetClient, глубже middleware), поэтому:
// платный кэш-статус → считаем и квотируем; неплатный (unpaid/unknown/просрочен)
// → пропускаем без счёта — вызов всё равно отклонит GetClient (или fail-open
// при недоступности InSales, как и прежде). Кэш свежий per-request (APIKeyMiddleware).
func usageMiddleware(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if usageService == nil {
			return next(ctx, req)
		}
		// Мета-тул-диспетчер сам по себе бесплатен: тарифицируется целевой тул,
		// который usageMiddleware считает на nested-диспетче (discovery.go).
		if req.Params.Name == "call_insales_tool" {
			return next(ctx, req)
		}
		insalesID, _ := ctx.Value(auth.InSalesIDKey).(string)
		if insalesID == "" {
			return next(ctx, req) // личный/непривязанный ключ — вне биллинга
		}
		if !billingLooksPaid(ctx) {
			return next(ctx, req) // не считаем отклонённые gate вызовы
		}
		// Триал = полный функционал (требование плана): лимит не применяется,
		// счёт ведём — честная статистика после триала.
		if trialActive(ctx) {
			shopID, _ := ctx.Value(auth.ShopIDKey).(string)
			usageService.Incr(insalesID, shopID, false)
			return next(ctx, req)
		}
		limit, _ := ctx.Value(auth.PlanLimitKey).(int64)
		if used := usageService.Used(insalesID); limit > 0 && used >= ceiling(ctx, limit) {
			slog.Warn("usage limit exceeded", "insales_id", insalesID, "used", used, "limit", limit)
			return usageExceededResult(used, limit), nil
		}
		shopID, _ := ctx.Value(auth.ShopIDKey).(string)
		crossed := limit > 0 && usageService.Used(insalesID) >= limit
		usageService.Incr(insalesID, shopID, crossed)
		return next(ctx, req)
	}
}

// trialActive — магазин на активном триале (trial_until в будущем).
func trialActive(ctx context.Context) bool {
	until, ok := ctx.Value(auth.TrialUntilKey).(*time.Time)
	return ok && until != nil && time.Now().Before(*until)
}

func billingLooksPaid(ctx context.Context) bool {
	// Компед-пользователь: счёт ведётся (статистика/overage) независимо от статуса оплаты.
	if exempt, _ := ctx.Value(auth.UserBillingExemptKey).(bool); exempt {
		return true
	}
	status, _ := ctx.Value(auth.ShopBillingStatusKey).(string)
	if status != core.BillingActive {
		return false
	}
	if until, ok := ctx.Value(auth.BillingUntilKey).(*time.Time); ok && until != nil && !time.Now().Before(*until) {
		return false
	}
	return true
}

// ceiling — базовый лимит или лимит+переполоса, если магазин имеет право на неё.
func ceiling(ctx context.Context, limit int64) int64 {
	overageUsed, _ := ctx.Value(auth.OverageUsedKey).(string)
	cleanMonths, _ := ctx.Value(auth.CleanMonthsKey).(int64)
	if core.AllowOverage(overageUsed, int(cleanMonths), time.Now()) {
		return core.OverageLimit(limit)
	}
	return limit
}

func usageExceededResult(used, limit int64) *mcp.CallToolResult {
	if limit <= 0 {
		return mcp.NewToolResultError("Месячный лимит вызовов инструментов исчерпан. Вызовы будут доступны с начала следующего расчётного месяца или после перехода на тариф выше — выбор тарифа в личном кабинете, раздел «Магазины».")
	}
	return mcp.NewToolResultError(
		"Месячный лимит вызовов инструментов исчерпан (" + strconv.FormatInt(used, 10) + "/" + strconv.FormatInt(limit, 10) +
			"). Вызовы будут доступны с начала следующего расчётного месяца или сразу после перехода на тариф выше — выбор тарифа в личном кабинете, раздел «Магазины».")
}
