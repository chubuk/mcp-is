//go:build integration

package storage

import (
	"context"
	"testing"
)

// Компед-пользователи: флаг billing_exempt, фильтр ListFiltered, ResetBillingState
// (статусы + зависшие next_plan_id, critic-2).
func TestUserBillingExemptAndFilter(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	users := NewUserRepository(pool)

	u, err := users.Create("comped-tester", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if got, _ := users.GetByID(u.ID); got.BillingExempt {
		t.Fatal("fresh user must not be billing_exempt")
	}
	if err := users.SetBillingExempt(ctx, u.ID, true); err != nil {
		t.Fatalf("set exempt: %v", err)
	}
	if got, _ := users.GetByID(u.ID); !got.BillingExempt {
		t.Fatal("billing_exempt must be TRUE after enable")
	}
	if err := users.SetBillingExempt(ctx, u.ID, false); err != nil {
		t.Fatalf("unset exempt: %v", err)
	}
	if got, _ := users.GetByID(u.ID); got.BillingExempt {
		t.Fatal("billing_exempt must be FALSE after disable")
	}

	// Фильтр списка.
	if err := users.SetBillingExempt(ctx, u.ID, true); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	byExempt, total, err := users.ListFiltered(1, 10, "", true)
	if err != nil || total == 0 {
		t.Fatalf("exempt filter = (%d users, %v)", total, err)
	}
	found := false
	for _, x := range byExempt {
		if x.ID == u.ID {
			found = true
		}
		if !x.BillingExempt {
			t.Fatal("exempt filter returned non-exempt user")
		}
	}
	if !found {
		t.Fatal("exempt user missing from exempt-filtered list")
	}
	both, _, err := users.ListFiltered(1, 10, "comped", true)
	if err != nil || len(both) != 1 {
		t.Fatalf("search+filter combined = %d users, %v; want 1", len(both), err)
	}
}

func TestResetBillingStateClearsDeferredPlans(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	plans := NewPlanRepository(pool)
	if err := plans.SeedDefaults(ctx, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	list, _ := plans.List(ctx)
	var pro string
	for _, p := range list {
		if p.Name == "Профи" {
			pro = p.ID
		}
	}
	u, err := users.Create("reset-tester", "", "", "", "", "x")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	shops := NewShopRepository(pool)
	s, err := shops.Create(u.ID, "R Shop", "reset-billing.myinsales.ru", "k", "enc", false, false, false, false)
	if err != nil {
		t.Fatalf("create shop: %v", err)
	}
	// Зависший deferred-переход + неоплаченный статус.
	if _, err := pool.Exec(ctx,
		`UPDATE shops SET billing_status='unpaid', billing_until=$2::timestamptz, next_plan_id=$3 WHERE id=$1`,
		s.ID, "2026-01-01T00:00:00Z", pro); err != nil {
		t.Fatalf("set stale state: %v", err)
	}
	if err := shops.ResetBillingState(ctx, u.ID); err != nil {
		t.Fatalf("reset: %v", err)
	}
	var status, until, next string
	if err := pool.QueryRow(ctx,
		`SELECT billing_status, COALESCE(billing_until::text,''), COALESCE(next_plan_id::text,'') FROM shops WHERE id=$1`,
		s.ID).Scan(&status, &until, &next); err != nil {
		t.Fatalf("reload shop: %v", err)
	}
	if status != "active" || until != "" || next != "" {
		t.Fatalf("reset state = (%q,%q,%q), want (active,'','')", status, until, next)
	}
}
