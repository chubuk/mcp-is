package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/mcp"
	"github.com/chubuk/mcp-is/internal/service"
	"github.com/chubuk/mcp-is/internal/storage"
)

// PlanHandler — тарифы: публичный прайс, выбор тарифа владельцем магазина,
// админ-CRUD тарифов, сброс триала, список расхождений цены.
type PlanHandler struct {
	plans    *storage.PlanRepository
	shops    *storage.ShopRepository
	installs storage.AppInstallRepositoryInterface
	usage    *storage.UsageRepository
	billing  *service.BillingService
}

func NewPlanHandler(
	plans *storage.PlanRepository,
	shops *storage.ShopRepository,
	installs storage.AppInstallRepositoryInterface,
	usage *storage.UsageRepository,
	billing *service.BillingService,
) *PlanHandler {
	return &PlanHandler{plans: plans, shops: shops, installs: installs, usage: usage, billing: billing}
}

type planDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Price        int    `json:"price"`         // ₽/мес; 0 = billing отключён
	MonthlyLimit int    `json:"monthly_limit"` // 0 = безлимит
	MaxAIKeys    int    `json:"max_ai_keys"`   // лимит ИИ-ключей на магазин; 0 = безлимит
	PDNLock      bool   `json:"pdn_lock"`      // ПДн-защита включена принудительно
	AllowedTools string `json:"allowed_tools"` // CSV; '' = все; токены group:/class:
	IsDefault    bool   `json:"is_default"`
	SortOrder    int    `json:"sort_order"`
}

func toPlanDTO(p *storage.Plan) planDTO {
	return planDTO{ID: p.ID, Name: p.Name, Price: p.Price, MonthlyLimit: p.MonthlyLimit, MaxAIKeys: p.MaxAIKeys, PDNLock: p.PDNLock, AllowedTools: p.AllowedTools, IsDefault: p.IsDefault, SortOrder: p.SortOrder}
}

// ListPublic handles GET /api/plans — прайс без авторизации (лендинг/SPA до логина).
func (h *PlanHandler) ListPublic(w http.ResponseWriter, r *http.Request) {
	list, err := h.plans.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load plans"})
		return
	}
	out := make([]planDTO, 0, len(list))
	for i := range list {
		out = append(out, toPlanDTO(&list[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

// ListAdmin handles GET /api/admin/plans.
func (h *PlanHandler) ListAdmin(w http.ResponseWriter, r *http.Request) {
	h.ListPublic(w, r)
}

type planRequest struct {
	Name         *string `json:"name,omitempty"`
	Price        *int    `json:"price,omitempty"`
	MonthlyLimit *int    `json:"monthly_limit,omitempty"`
	MaxAIKeys    *int    `json:"max_ai_keys,omitempty"`
	PDNLock      *bool   `json:"pdn_lock,omitempty"`
	AllowedTools *string `json:"allowed_tools,omitempty"`
	IsDefault    *bool   `json:"is_default,omitempty"`
	SortOrder    *int    `json:"sort_order,omitempty"`
}

func (h *PlanHandler) validate(req *planRequest) string {
	if req.Price != nil && *req.Price < 0 {
		return "цена не может быть отрицательной"
	}
	if req.MonthlyLimit != nil && *req.MonthlyLimit < 0 {
		return "лимит не может быть отрицательным"
	}
	if req.MaxAIKeys != nil && *req.MaxAIKeys < 0 {
		return "лимит ИИ-ключей не может быть отрицательным (0 = безлимит)"
	}
	if req.AllowedTools != nil {
		if err := mcp.ValidateToolTokens(*req.AllowedTools); err != nil {
			return err.Error()
		}
	}
	if req.Name != nil && *req.Name == "" {
		return "название обязательно"
	}
	return ""
}

// Create handles POST /api/admin/plans.
func (h *PlanHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if msg := h.validate(&req); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	p := &storage.Plan{
		Name:         *req.Name,
		Price:        derefInt(req.Price, 0),
		MonthlyLimit: derefInt(req.MonthlyLimit, 0),
		MaxAIKeys:    derefInt(req.MaxAIKeys, 0),
		PDNLock:      derefBool(req.PDNLock, false),
		AllowedTools: derefStr(req.AllowedTools),
		IsDefault:    derefBool(req.IsDefault, false),
		SortOrder:    derefInt(req.SortOrder, 100),
	}
	created, err := h.plans.Create(r.Context(), p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "тариф с таким названием уже существует"})
		return
	}
	if created.IsDefault {
		if err := h.plans.EnsureSingleDefault(r.Context(), created.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to set default"})
			return
		}
		created.IsDefault = true
	}
	slog.Info("plan created", "id", created.ID, "name", created.Name, "price", created.Price)
	writeJSON(w, http.StatusCreated, toPlanDTO(created))
}

// Update handles PUT /api/admin/plans/{id}.
func (h *PlanHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := h.plans.GetByID(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "тариф не найден"})
		return
	}
	var req planRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if msg := h.validate(&req); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	p := *existing
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Price != nil {
		p.Price = *req.Price
	}
	if req.MonthlyLimit != nil {
		p.MonthlyLimit = *req.MonthlyLimit
	}
	if req.MaxAIKeys != nil {
		p.MaxAIKeys = *req.MaxAIKeys
	}
	if req.PDNLock != nil {
		p.PDNLock = *req.PDNLock
	}
	if req.AllowedTools != nil {
		p.AllowedTools = *req.AllowedTools
	}
	if req.IsDefault != nil {
		p.IsDefault = *req.IsDefault
	}
	if req.SortOrder != nil {
		p.SortOrder = *req.SortOrder
	}
	updated, err := h.plans.Update(r.Context(), id, &p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to update plan"})
		return
	}
	if updated.IsDefault {
		if err := h.plans.EnsureSingleDefault(r.Context(), id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to set default"})
			return
		}
	}
	// Смена цены/лимита не перепевыставляет активные charge: новая цена попадает
	// в счёт при следующем создании/смене тарифа (поведение InSales, см. INSALES-APP.md).
	slog.Info("plan updated", "id", id, "price", updated.Price, "limit", updated.MonthlyLimit)
	writeJSON(w, http.StatusOK, toPlanDTO(updated))
}

// Delete handles DELETE /api/admin/plans/{id} — запрещено для используемого и дефолтного.
func (h *PlanHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.plans.Delete(r.Context(), id); err != nil {
		if errors.Is(err, storage.ErrPlanInUse) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "тариф назначен магазинам — сначала переведите их на другой тариф"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "не удалось удалить тариф (дефолтный тариф удалять нельзя)"})
		return
	}
	slog.Info("plan deleted", "id", id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ShopPlan handles GET /api/shops/{id}/plan — состояние тарифа/usage для владельца.
func (h *PlanHandler) ShopPlan(w http.ResponseWriter, r *http.Request) {
	shopID := r.PathValue("id")
	shop, err := h.shops.GetByID(shopID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "магазин не найден"})
		return
	}
	userID, _ := r.Context().Value(auth.UserIDKey).(string)
	if shop.UserID != userID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "нет доступа к магазину"})
		return
	}
	info, err := h.billing.ShopPlanInfo(r.Context(), shopID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load plan info"})
		return
	}
	resp := map[string]any{
		"plan":         toPlanDTO(info.Plan),
		"trial_used":   info.TrialUsed,
		"overage_used": info.OverageUsed,
		"clean_months": info.CleanMonths,
		"used":         info.Used,
		"month":        info.Month,
		"billing": map[string]any{
			"status":  shop.BillingStatus,
			"until":   timePtrJSON(shop.BillingUntil),
			"pay_url": shop.BillingPayURL,
		},
	}
	if info.NextPlan != nil {
		resp["next_plan"] = toPlanDTO(info.NextPlan)
	}
	if info.TrialUntil != nil {
		resp["trial_until"] = info.TrialUntil.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
}

// SwitchPlan handles POST /api/shops/{id}/plan {plan_id} — выбор тарифа владельцем.
func (h *PlanHandler) SwitchPlan(w http.ResponseWriter, r *http.Request) {
	shopID := r.PathValue("id")
	shop, err := h.shops.GetByID(shopID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "магазин не найден"})
		return
	}
	userID, _ := r.Context().Value(auth.UserIDKey).(string)
	if shop.UserID != userID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "нет доступа к магазину"})
		return
	}
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PlanID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	plan, charge, immediate, err := h.billing.SwitchPlan(r.Context(), shopID, req.PlanID)
	if err != nil {
		slog.Warn("switch plan failed", "error", err, "shop_id", shopID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Наши записи: immediate (нет charge / триал / pending / blocked) — сразу;
	// иначе отложенный переход — воркер применит при paid_till.
	if immediate {
		err = h.shops.SetPlan(r.Context(), shopID, plan.ID)
	} else {
		err = h.shops.SetNextPlan(r.Context(), shopID, plan.ID)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to persist plan"})
		return
	}

	status := "deferred"
	if immediate {
		status = "immediate"
	}
	resp := map[string]any{
		"status": status,
		"plan":   toPlanDTO(plan),
		"note":   "Новая цена вступит в силу с даты следующего платежа; текущий оплаченный период сохраняется.",
	}
	if immediate {
		resp["note"] = "Тариф применён."
	}
	if cu := chargeURL(charge); cu != "" {
		resp["confirmation_url"] = cu
	}
	if shop.BillingUntil != nil {
		resp["applies_at"] = shop.BillingUntil.Format(time.RFC3339)
	}
	slog.Info("plan switched", "shop_id", shopID, "plan", plan.Name, "status", status)
	writeJSON(w, http.StatusOK, resp)
}

// TrialReset handles POST /api/admin/trials/reset {insales_id}.
func (h *PlanHandler) TrialReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InsalesID string `json:"insales_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InsalesID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.billing.ResetTrial(r.Context(), req.InsalesID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	slog.Info("trial reset", "insales_id", req.InsalesID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// Stale handles GET /api/admin/billing/stale — магазины, у которых сумма активного
// charge не совпадает с ценой назначенного тарифа (после правки тарифа админом).
func (h *PlanHandler) Stale(w http.ResponseWriter, r *http.Request) {
	rows, err := h.shops.ListBillingStale(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load stale list"})
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func chargeURL(charge map[string]any) string {
	for _, k := range []string{"confirmation_url", "url"} {
		if s, _ := charge[k].(string); len(s) > 4 && s[:4] == "http" {
			return s
		}
	}
	return ""
}

func derefInt(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

func derefBool(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func timePtrJSON(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339)
}
