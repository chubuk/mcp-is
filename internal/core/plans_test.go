package core

import (
	"errors"
	"testing"
	"time"
)

func TestOverageLimit(t *testing.T) {
	cases := []struct {
		limit, want int64
	}{
		{0, 0}, {-5, 0},
		{1000, 1200},
		{5000, 6000},
		{7, 8}, // 7 + 1 (integer div)
	}
	for _, c := range cases {
		if got := OverageLimit(c.limit); got != c.want {
			t.Errorf("OverageLimit(%d) = %d, want %d", c.limit, got, c.want)
		}
	}
}

func TestCurrentMonth(t *testing.T) {
	msk := time.FixedZone("MSK", 3*3600)
	// 31 янв 23:30 UTC = 1 фев 02:30 MSK → месяц февраль
	now := time.Date(2026, 1, 31, 23, 30, 0, 0, time.UTC)
	if got := CurrentMonth(now); got != "2026-02" {
		t.Errorf("CurrentMonth = %s, want 2026-02", got)
	}
	now = time.Date(2026, 2, 1, 10, 0, 0, 0, msk)
	if got := CurrentMonth(now); got != "2026-02" {
		t.Errorf("CurrentMonth(MSK) = %s, want 2026-02", got)
	}
}

func TestTrialExpiry(t *testing.T) {
	t1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.Add(3 * 24 * time.Hour)
	if got := TrialExpiry(nil, nil); got != nil {
		t.Errorf("nil+nil = %v, want nil", got)
	}
	if got := TrialExpiry(&t2, nil); got != &t2 {
		t.Errorf("ours only = %v", got)
	}
	if got := TrialExpiry(&t1, &t2); got != &t1 {
		t.Errorf("earlier = %v, want %v", got, t1)
	}
}

func TestAllowOverage(t *testing.T) {
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		used  string
		clean int
		allow bool
		note  string
	}{
		{"", 0, true, "never used"},
		{"2026-03", 0, false, "used last month, no clean month yet"},
		{"2026-02", 1, true, "one clean month after overage"},
		{"2026-01", 2, true, "two clean months"},
		// clean>0 при overage_used в прошлом месяце недостижимо: rollover сбрасывает
		// счётчик в месяц перерасхода (RolloverOverage), поэтому "clean до overage" не бывает.
	}
	for _, c := range cases {
		if got := AllowOverage(c.used, c.clean, now); got != c.allow {
			t.Errorf("AllowOverage(%q,%d) [%s] = %v, want %v", c.used, c.clean, c.note, got, c.allow)
		}
	}
}

func TestRolloverOverage(t *testing.T) {
	cases := []struct {
		note      string
		in        RolloverInput
		wantUsed  string
		wantClean int
	}{
		{"exceeded → overage fixed, clean reset", RolloverInput{OverageUsed: "2026-01", CleanMonths: 2, LastMonthUsage: 1201, Limit: 1000, BillingOK: true}, "2026-03", 0},
		{"within limit + paid → clean month", RolloverInput{OverageUsed: "2026-01", CleanMonths: 0, LastMonthUsage: 900, Limit: 1000, BillingOK: true}, "2026-01", 1},
		{"within limit but unpaid → no clean credit", RolloverInput{OverageUsed: "2026-01", CleanMonths: 0, LastMonthUsage: 900, Limit: 1000, BillingOK: false}, "2026-01", 0},
		{"exactly at limit is clean", RolloverInput{OverageUsed: "2026-01", CleanMonths: 0, LastMonthUsage: 1000, Limit: 1000, BillingOK: true}, "2026-01", 1},
		{"unlimited plan: no overage tracking", RolloverInput{LastMonthUsage: 999999, Limit: 0, BillingOK: true}, "", 0},
	}
	for _, c := range cases {
		used, clean := RolloverOverage(c.in, "2026-03")
		if used != c.wantUsed || clean != c.wantClean {
			t.Errorf("[%s] = (%q,%d), want (%q,%d)", c.note, used, clean, c.wantUsed, c.wantClean)
		}
	}
}

func TestErrUsageExceededSentinel(t *testing.T) {
	wrapped := errors.Join(ErrUsageExceeded)
	if !errors.Is(wrapped, ErrUsageExceeded) {
		t.Error("ErrUsageExceeded must be errors.Is-matchable")
	}
}
