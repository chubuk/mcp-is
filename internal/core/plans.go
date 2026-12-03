package core

import (
	"errors"
	"time"
)

// ErrUsageExceeded — месячный лимит вызовов исчерпан (MCP toolError мапит в понятное сообщение).
var ErrUsageExceeded = errors.New("monthly usage limit exceeded")

// OverageShare — доля переполосы сверх базового лимита (+20%), задаётся один раз.
const OverageShare = 5 // 1/5 = 20%

// OverageLimit возвращает потолок с переполосой (limit + 20%). limit<=0 — безлимит.
func OverageLimit(limit int64) int64 {
	if limit <= 0 {
		return 0
	}
	return limit + limit/OverageShare
}

// CurrentMonth возвращает ключ месяца 'YYYY-MM' в часовом поясе InSales (MSK) —
// тот же пояс, что у платёжных дат API.
func CurrentMonth(now time.Time) string {
	return now.In(msck).Format("2006-01")
}

// TrialExpiry — ранняя из двух дат окончания триала (наша БД и InSales); nil если обе пусты.
func TrialExpiry(ours, insales *time.Time) *time.Time {
	switch {
	case ours == nil:
		return insales
	case insales == nil:
		return ours
	case ours.Before(*insales):
		return ours
	default:
		return insales
	}
}

// AllowOverage reports whether the shop may consume the +20% overage band this period.
// overageUsed — месяц последнего использования переполосы (” = никогда);
// cleanMonths — сколько закрытых месяцев подряд магазин был в пределах лимита при
// исправной оплате. Правило: переполоса доступна, пока ею не воспользовались; после
// использования — восстанавливается после одного полного «чистого» месяца.
func AllowOverage(overageUsed string, cleanMonths int, now time.Time) bool {
	if overageUsed == "" {
		return true
	}
	return cleanMonths >= 1
}

// RolloverInput — состояние магазина на границе месяца.
type RolloverInput struct {
	OverageUsed    string
	CleanMonths    int
	LastMonthUsage int64
	Limit          int64
	BillingOK      bool // весь прошлый месяц подписка была активна (без unpaid/expired)
}

// RolloverOverage вычисляет новое состояние переполосы при смене месяца.
// Превысил лимит в закрытом месяце → переполоса зафиксирована, счётчик чистых месяцев
// сброшен. Был в лимите и оплачен → чистый месяц засчитывается.
func RolloverOverage(in RolloverInput, lastMonth string) (string, int) {
	if in.Limit > 0 && in.LastMonthUsage > in.Limit {
		return lastMonth, 0
	}
	clean := in.CleanMonths
	if in.BillingOK && in.Limit > 0 {
		clean++
	}
	return in.OverageUsed, clean
}
