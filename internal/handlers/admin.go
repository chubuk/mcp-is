package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/email"
	"github.com/chubuk/mcp-is/internal/storage"
	"golang.org/x/crypto/bcrypt"
)

type AdminHandler struct {
	userRepo  storage.UserRepositoryInterface
	shopRepo  storage.ShopRepositoryInterface
	aiKeyRepo storage.AIKeyRepositoryInterface
	jwtMgr    *auth.JWTManager
	emailSvc  *email.Service
}

func NewAdminHandler(userRepo storage.UserRepositoryInterface, shopRepo storage.ShopRepositoryInterface, aiKeyRepo storage.AIKeyRepositoryInterface, jwtMgr *auth.JWTManager, emailSvc *email.Service) *AdminHandler {
	return &AdminHandler{userRepo: userRepo, shopRepo: shopRepo, aiKeyRepo: aiKeyRepo, jwtMgr: jwtMgr, emailSvc: emailSvc}
}

type UserResponse struct {
	ID            string `json:"id"`
	Nickname      string `json:"nickname"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	Role          string `json:"role"`
	IsActive      bool   `json:"is_active"`
	BillingExempt bool   `json:"billing_exempt"` // оплата не требуется (компед)
	CreatedAt     string `json:"created_at,omitempty"`
	Error         string `json:"error,omitempty"`
}

type RoleRequest struct {
	Role string `json:"role"`
}

type StatusRequest struct {
	IsActive bool `json:"is_active"`
}

type StatsResponse struct {
	TotalUsers  int `json:"total_users"`
	TotalShops  int `json:"total_shops"`
	TotalAIKeys int `json:"total_ai_keys"`
}

func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "некорректный запрос"})
		return
	}

	if msg := validateNewUser(req.Nickname, req.Password); msg != "" {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: msg})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		slog.Error("hash password", "error", err)
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "внутренняя ошибка"})
		return
	}

	user, err := h.userRepo.Create(req.Nickname, req.Email, req.Phone, req.FirstName, req.LastName, string(hash))
	if err != nil {
		slog.Warn("admin create user failed", "error", err)
		writeJSON(w, http.StatusConflict, UserResponse{Error: "пользователь с таким никнеймом, email или телефоном уже существует"})
		return
	}

	if err := h.userRepo.UpdateRequirePasswordChange(user.ID, true); err != nil {
		slog.Error("set require_password_change", "error", err, "user_id", user.ID)
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "внутренняя ошибка"})
		return
	}

	callerID := r.Context().Value(auth.UserIDKey).(string)
	slog.Info("user created by admin", "id", user.ID, "nickname", user.Nickname, "by", callerID)
	writeJSON(w, http.StatusCreated, UserResponse{
		ID: user.ID, Nickname: user.Nickname, Email: user.Email, Phone: user.Phone,
		FirstName: user.FirstName, LastName: user.LastName, Role: user.Role,
		IsActive: user.IsActive, CreatedAt: user.CreatedAt,
	})
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	query := r.URL.Query().Get("q")
	exemptOnly := r.URL.Query().Get("exempt") == "1" || r.URL.Query().Get("exempt") == "true"

	users, total, err := h.userRepo.ListFiltered(page, perPage, query, exemptOnly)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
	}

	result := make([]UserResponse, len(users))
	for i, u := range users {
		result[i] = UserResponse{
			ID: u.ID, Nickname: u.Nickname, Email: u.Email, Phone: u.Phone,
			FirstName: u.FirstName, LastName: u.LastName, Role: u.Role,
			IsActive: u.IsActive, BillingExempt: u.BillingExempt, CreatedAt: u.CreatedAt,
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":    result,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *AdminHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")

	user, err := h.userRepo.GetByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}

	writeJSON(w, http.StatusOK, UserResponse{
		ID: user.ID, Nickname: user.Nickname, Email: user.Email, Phone: user.Phone,
		FirstName: user.FirstName, LastName: user.LastName, Role: user.Role,
		IsActive: user.IsActive, BillingExempt: user.BillingExempt, CreatedAt: user.CreatedAt,
	})
}

// UpdateBillingExempt включает/выключает пользователю компед-режим (оплата не
// требуется). Включение сбрасывает статусы магазинов и отложенные переходы:
// иначе зависший next_plan_id перебил бы тариф после снятия флага (critic-2).
func (h *AdminHandler) UpdateBillingExempt(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := r.Context().Value(auth.UserIDKey).(string)
	callerRole, _ := r.Context().Value(auth.RoleKey).(string)
	if callerRole != "admin" && callerRole != "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "insufficient permissions"})
		return
	}

	target, err := h.userRepo.GetByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}
	if target.Role == "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot change super_admin billing exemption"})
		return
	}
	if targetID == callerID {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot change your own billing exemption"})
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "invalid request body"})
		return
	}

	if err := h.userRepo.SetBillingExempt(r.Context(), targetID, req.Enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to update billing exemption"})
		return
	}
	if req.Enabled {
		if err := h.shopRepo.ResetBillingState(r.Context(), targetID); err != nil {
			writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to reset shop billing state"})
			return
		}
	}
	slog.Info("billing exemption updated", "target", targetID, "enabled", req.Enabled, "by", callerID)
	writeJSON(w, http.StatusOK, UserResponse{ID: targetID, BillingExempt: req.Enabled})
}

func (h *AdminHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := r.Context().Value(auth.UserIDKey).(string)
	callerRole := r.Context().Value(auth.RoleKey).(string)

	target, err := h.userRepo.GetByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}

	if target.Role == "super_admin" && targetID != callerID {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot change super_admin role"})
		return
	}

	if callerRole != "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "only super_admin can change roles"})
		return
	}

	var req RoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "invalid request body"})
		return
	}

	if req.Role != "user" && req.Role != "admin" && req.Role != "super_admin" {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "invalid role"})
		return
	}

	if err := h.userRepo.UpdateRole(targetID, req.Role); err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to update role"})
		return
	}

	slog.Info("role updated", "target", targetID, "new_role", req.Role, "by", callerID)
	writeJSON(w, http.StatusOK, UserResponse{ID: targetID, Role: req.Role})
}

func (h *AdminHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := r.Context().Value(auth.UserIDKey).(string)

	target, err := h.userRepo.GetByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}

	if target.Role == "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot block super_admin"})
		return
	}

	if targetID == callerID {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot block yourself"})
		return
	}

	var req StatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "invalid request body"})
		return
	}

	if err := h.userRepo.UpdateStatus(targetID, req.IsActive); err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to update status"})
		return
	}

	slog.Info("status updated", "target", targetID, "active", req.IsActive, "by", callerID)
	writeJSON(w, http.StatusOK, UserResponse{ID: targetID, IsActive: req.IsActive})
}

func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := r.Context().Value(auth.UserIDKey).(string)

	target, err := h.userRepo.GetByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}

	if target.Role == "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot delete super_admin"})
		return
	}

	if targetID == callerID {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot delete yourself"})
		return
	}

	if err := h.userRepo.Delete(targetID); err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to delete user"})
		return
	}

	slog.Info("user deleted", "target", targetID, "nickname", target.Nickname, "by", callerID)
	writeJSON(w, http.StatusOK, UserResponse{ID: targetID})
}

func (h *AdminHandler) Stats(w http.ResponseWriter, r *http.Request) {
	users, _ := h.userRepo.Count()
	shops := 0
	keys := 0

	allUsers, err := h.userRepo.ListAll()
	if err == nil {
		for _, u := range allUsers {
			s, _ := h.shopRepo.ListByUserID(u.ID)
			shops += len(s)
			k, _ := h.aiKeyRepo.ListByUserID(u.ID)
			keys += len(k)
		}
	}

	writeJSON(w, http.StatusOK, StatsResponse{
		TotalUsers:  users,
		TotalShops:  shops,
		TotalAIKeys: keys,
	})
}

type ImpersonateResponse struct {
	Token    string `json:"token"`
	UserID   string `json:"user_id"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
}

func (h *AdminHandler) Impersonate(w http.ResponseWriter, r *http.Request) {
	callerID := r.Context().Value(auth.UserIDKey).(string)
	callerRole := r.Context().Value(auth.RoleKey).(string)

	if callerRole != "super_admin" && callerRole != "admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "only admins can impersonate"})
		return
	}

	targetID := r.PathValue("id")
	if targetID == callerID {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot impersonate yourself"})
		return
	}

	target, err := h.userRepo.GetByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "user not found"})
		return
	}

	if target.Role == "super_admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "cannot impersonate super_admin"})
		return
	}

	if callerRole == "admin" && target.Role == "admin" {
		writeJSON(w, http.StatusForbidden, UserResponse{Error: "admin cannot impersonate another admin"})
		return
	}

	token, err := h.jwtMgr.GenerateTokenWithImpersonator(target.ID, target.Nickname, target.Role, target.TokenVersion, callerID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to generate token"})
		return
	}

	slog.Info("impersonate started", "target", targetID, "target_nickname", target.Nickname, "by", callerID, "by_role", callerRole)
	writeJSON(w, http.StatusOK, ImpersonateResponse{
		Token:    token,
		UserID:   target.ID,
		Nickname: target.Nickname,
		Role:     target.Role,
	})
}

func (h *AdminHandler) StopImpersonate(w http.ResponseWriter, r *http.Request) {
	callerID := r.Context().Value(auth.UserIDKey).(string)
	impersonatorID, ok := r.Context().Value(auth.ImpersonatorIDKey).(string)
	if !ok || impersonatorID == "" {
		writeJSON(w, http.StatusBadRequest, UserResponse{Error: "not impersonating"})
		return
	}

	admin, err := h.userRepo.GetByID(impersonatorID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, UserResponse{Error: "admin not found"})
		return
	}

	token, err := h.jwtMgr.GenerateToken(admin.ID, admin.Nickname, admin.Role, admin.TokenVersion)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, UserResponse{Error: "failed to generate token"})
		return
	}

	slog.Info("impersonate stopped", "impersonator", impersonatorID, "was_using", callerID)
	writeJSON(w, http.StatusOK, ImpersonateResponse{
		Token:    token,
		UserID:   admin.ID,
		Nickname: admin.Nickname,
		Role:     admin.Role,
	})
}

type SMTPStatusResponse struct {
	Disabled bool   `json:"disabled"`
	Host     string `json:"host,omitempty"`
	Port     string `json:"port,omitempty"`
	From     string `json:"from,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (h *AdminHandler) SMTPStatus(w http.ResponseWriter, r *http.Request) {
	cfg := h.emailSvc.Config()
	writeJSON(w, http.StatusOK, SMTPStatusResponse{
		Disabled: h.emailSvc.IsDisabled(),
		Host:     cfg.Host,
		Port:     cfg.Port,
		From:     cfg.From,
	})
}

type TestSMTPRequest struct {
	Email string `json:"email"`
}

func (h *AdminHandler) TestSMTP(w http.ResponseWriter, r *http.Request) {
	var req TestSMTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
		writeJSON(w, http.StatusBadRequest, SMTPStatusResponse{Error: "email is required"})
		return
	}

	if h.emailSvc.IsDisabled() {
		writeJSON(w, http.StatusBadRequest, SMTPStatusResponse{Error: "SMTP not configured", Disabled: true})
		return
	}

	if err := h.emailSvc.SendTest(req.Email); err != nil {
		slog.Error("SMTP test failed", "to", req.Email, "error", err)
		writeJSON(w, http.StatusInternalServerError, SMTPStatusResponse{Error: "failed to send: " + err.Error()})
		return
	}

	slog.Info("SMTP test sent", "to", req.Email)
	writeJSON(w, http.StatusOK, SMTPStatusResponse{})
}
