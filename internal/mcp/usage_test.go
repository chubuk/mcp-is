package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/core"
	"github.com/chubuk/mcp-is/internal/storage"
	"github.com/mark3labs/mcp-go/mcp"
)

type fakeUsageStore struct {
	db     map[string]int64 // "id|month" -> calls
	flushN int
}

func (f *fakeUsageStore) Get(_ context.Context, id, month string) (int64, error) {
	return f.db[id+"|"+month], nil
}

func (f *fakeUsageStore) BulkIncr(_ context.Context, deltas []storage.UsageDelta) error {
	f.flushN++
	for _, d := range deltas {
		key := d.InsalesID + "|" + d.Month
		f.db[key] += d.Calls
	}
	return nil
}

func newTestUsage(t *testing.T) (*UsageService, *fakeUsageStore) {
	t.Helper()
	f := &fakeUsageStore{db: map[string]int64{}}
	u := NewUsageService(f)
	t.Cleanup(u.Stop)
	return u, f
}

func usageCtx(insalesID string, limit int64, overageUsed string, cleanMonths int64, status string, until *time.Time) context.Context {
	ctx := context.Background()
	ctx = context.WithValue(ctx, auth.InSalesIDKey, insalesID)
	ctx = context.WithValue(ctx, auth.ShopIDKey, "shop-1")
	ctx = context.WithValue(ctx, auth.PlanLimitKey, limit)
	ctx = context.WithValue(ctx, auth.PlanAllowedToolsKey, "")
	ctx = context.WithValue(ctx, auth.OverageUsedKey, overageUsed)
	ctx = context.WithValue(ctx, auth.CleanMonthsKey, cleanMonths)
	ctx = context.WithValue(ctx, auth.ShopBillingStatusKey, status)
	ctx = context.WithValue(ctx, auth.BillingUntilKey, until)
	return ctx
}

func okHandler(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("ok"), nil
}

func TestUsageMiddlewareBlocksAtBaseLimitWhenOverageLocked(t *testing.T) {
	u, _ := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	// 1000/1000 уже израсходовано, переполоса залочена (использована в прошлом месяце, 0 чистых)
	u.baseline["1"] = &usageBaseline{loaded: true, value: 1000}
	ctx := usageCtx("1", 1000, "2026-01", 0, core.BillingActive, nil)
	res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{})
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected blocked result, got err=%v res=%v", err, res)
	}
}

// SetUsageServiceForTest — тривиальная обёртка для читаемости тестов (возвращает прежнее значение).
func SetUsageServiceForTest(u *UsageService) *UsageService {
	old := usageService
	SetUsageService(u)
	return old
}

func TestUsageMiddlewareAllowsOverageTo120(t *testing.T) {
	u, _ := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	// 1000/1000 использовано, переполоса доступна (никогда не использовалась)
	u.baseline["1"] = &usageBaseline{loaded: true, value: 1000}
	ctx := usageCtx("1", 1000, "", 0, core.BillingActive, nil)
	res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{})
	if err != nil || (res != nil && res.IsError) {
		t.Fatalf("call within overage must pass, got err=%v res=%v", err, res)
	}

	// 1200/1000 — потолок переполосы достигнут, блок
	u.baseline["1"].value = 1200
	res, err = usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{})
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected block at 120%%, got err=%v res=%v", err, res)
	}
}

func TestUsageMiddlewareUnlimitedBypass(t *testing.T) {
	u, _ := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	u.baseline["1"] = &usageBaseline{loaded: true, value: 999999}
	ctx := usageCtx("1", 0, "", 0, core.BillingActive, nil)
	if res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{}); err != nil || (res != nil && res.IsError) {
		t.Fatalf("unlimited plan must never block, got err=%v res=%v", err, res)
	}
}

func TestUsageMiddlewareSkipsUnpaid(t *testing.T) {
	u, f := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	past := time.Now().Add(-time.Hour)
	ctx := usageCtx("1", 1000, "", 0, core.BillingUnpaid, &past)
	if res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{}); err != nil || (res != nil && res.IsError) {
		t.Fatalf("unpaid passes through (gate rejects later), got err=%v res=%v", err, res)
	}
	if got := u.Used("1"); got != 0 {
		t.Fatalf("unpaid call must not be counted, used=%d", got)
	}
	if len(f.db) != 0 {
		t.Fatalf("no flush expected")
	}
}

func TestUsageServiceFlushPersistsCounts(t *testing.T) {
	u, f := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	u.baseline["42"] = &usageBaseline{loaded: true, value: 10}
	u.Incr("42", "shop-42", true)
	u.flush()

	if got := u.Used("42"); got != 11 {
		t.Fatalf("after flush Used = %d, want 11", got)
	}
	if got := f.db["42|"+core.CurrentMonth(time.Now())]; got != 1 {
		t.Fatalf("db calls = %d, want 1 (delta от baseline 10)", got)
	}
	if f.flushN != 1 {
		t.Fatalf("flush count = %d, want 1", f.flushN)
	}
	if !u.crossed["42"] && u.baseline["42"].value != 11 {
		t.Fatalf("baseline after flush = %d, want 11", u.baseline["42"].value)
	}
}

func TestUsageServiceMonthRolloverResets(t *testing.T) {
	u, _ := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	u.baseline["1"] = &usageBaseline{loaded: true, value: 100}
	u.mu.Lock()
	u.month = "2000-01" // симулируем смену месяца
	u.mu.Unlock()
	if got := u.Used("1"); got != 0 {
		t.Fatalf("after rollover Used = %d, want 0", got)
	}
}

func TestUsageMiddlewareSkipsMetaTool(t *testing.T) {
	u, f := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	// call_insales_tool сам по себе не считается — только вложенный тул (nested).
	ctx := usageCtx("1", 1000, "", 0, core.BillingActive, nil)
	req := mcp.CallToolRequest{}
	req.Params.Name = "call_insales_tool"
	if res, err := usageMiddleware(okHandler)(ctx, req); err != nil || (res != nil && res.IsError) {
		t.Fatalf("meta tool passes free, got err=%v res=%v", err, res)
	}
	if got := u.Used("1"); got != 0 {
		t.Fatalf("meta tool must not be counted, used=%d", got)
	}
	_ = f
}

func TestUsageMiddlewareTrialUnlimited(t *testing.T) {
	u, _ := newTestUsage(t)
	old := SetUsageServiceForTest(u)
	t.Cleanup(func() { SetUsageService(old) })

	// Активный триал: лимит 3000, usage 9999 — вызовы проходят и считаются без блокировки.
	u.baseline["1"] = &usageBaseline{loaded: true, value: 9999}
	trialEnd := time.Now().Add(24 * time.Hour)
	ctx := usageCtx("1", 3000, "", 0, core.BillingActive, nil)
	ctx = context.WithValue(ctx, auth.TrialUntilKey, &trialEnd)
	if res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{}); err != nil || (res != nil && res.IsError) {
		t.Fatalf("active trial must bypass limit, got err=%v res=%v", err, res)
	}
	if got := u.Used("1"); got != 10000 {
		t.Fatalf("trial call must be counted, used=%d want 10000", got)
	}

	// Триал истёк — блок по лимиту снова действует.
	past := time.Now().Add(-time.Hour)
	ctx = context.WithValue(ctx, auth.TrialUntilKey, &past)
	if res, err := usageMiddleware(okHandler)(ctx, mcp.CallToolRequest{}); err != nil || res == nil || !res.IsError {
		t.Fatalf("expired trial must enforce limit, got err=%v res=%v", err, res)
	}
}

func TestToolErrorMapsUsageExceeded(t *testing.T) {
	res := toolError(errors.Join(core.ErrUsageExceeded))
	if res == nil || !res.IsError {
		t.Fatalf("toolError must map ErrUsageExceeded, got %v", res)
	}
	txt, ok := res.Content[0].(mcp.TextContent)
	if !ok || !strings.Contains(txt.Text, "лимит") {
		t.Fatalf("expected usage limit message, got %#v", res.Content[0])
	}
}

// Компед-пользователь: счёт ведётся независимо от статуса оплаты (статистика/overage).
func TestBillingLooksPaid_Exempt(t *testing.T) {
	ctx := context.WithValue(context.Background(), auth.UserBillingExemptKey, true)
	ctx = context.WithValue(ctx, auth.ShopBillingStatusKey, "unpaid")
	if !billingLooksPaid(ctx) {
		t.Fatal("exempt user must always look paid (counting continues)")
	}
}
