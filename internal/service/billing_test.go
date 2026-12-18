package service

import (
	"testing"
	"time"
)

func TestClassifyCharge(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	future := "2026-07-01T00:00:00Z"
	past := "2026-06-01T00:00:00Z"

	cases := []struct {
		note   string
		charge map[string]any
		want   chargeState
	}{
		{"nil → none", nil, chargeNone},
		{"пустой charge → pending", map[string]any{}, chargePending},
		{"paid_till в будущем → live", map[string]any{"paid_till": future}, chargeLive},
		{"trial в будущем → live", map[string]any{"trial_expired_at": future}, chargeLive},
		{"blocked → blocked (даже с paid_till)", map[string]any{"blocked": true, "paid_till": future}, chargeBlocked},
		{"paid_till истёк → live (не pending: обновляем PUT)", map[string]any{"paid_till": past}, chargeLive},
		{"trial истёк, paid нет → pending", map[string]any{"trial_expired_at": past}, chargePending},
	}
	for _, c := range cases {
		if got := ClassifyCharge(c.charge, now); got != c.want {
			t.Errorf("[%s] = %d, want %d", c.note, got, c.want)
		}
	}
}

func TestChargeMonthly(t *testing.T) {
	cases := []struct {
		in   map[string]any
		want int
	}{
		{nil, 0},
		{map[string]any{"monthly": float64(990)}, 990},
		{map[string]any{"monthly": "2490"}, 2490},
		{map[string]any{}, 0},
	}
	for i, c := range cases {
		if got := ChargeMonthly(c.in); got != c.want {
			t.Errorf("case %d: ChargeMonthly = %d, want %d", i, got, c.want)
		}
	}
}

func TestTrialDivergence(t *testing.T) {
	requested := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		note   string
		charge map[string]any
		want   string
	}{
		{"nil charge → no-body", nil, "no-body"},
		{"пустой charge → no-date", map[string]any{}, "no-date"},
		{"пустая дата → no-date", map[string]any{"trial_expired_at": ""}, "no-date"},
		{"мусорная дата → no-date", map[string]any{"trial_expired_at": "garbage"}, "no-date"},
		{"совпадает → пусто", map[string]any{"trial_expired_at": "2026-12-25"}, ""},
		{"в пределах суток → пусто", map[string]any{"trial_expired_at": "2026-12-26T11:00:00Z"}, ""},
		{"сдвиг >24ч → override", map[string]any{"trial_expired_at": "2027-01-17"}, "override"},
	}
	for _, c := range cases {
		if got := trialDivergence(requested, c.charge); got != c.want {
			t.Errorf("[%s] = %q, want %q", c.note, got, c.want)
		}
	}
}
