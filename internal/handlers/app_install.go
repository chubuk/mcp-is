package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/chubuk/mcp-is/internal/appinstall"
	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/core"
	"github.com/chubuk/mcp-is/internal/email"
	"github.com/chubuk/mcp-is/internal/integration/insales"
	"github.com/chubuk/mcp-is/internal/service"
	"github.com/chubuk/mcp-is/internal/storage"
	"golang.org/x/crypto/bcrypt"
)

// SettingsGetter is the settings-repository slice the billing price needs
// (defined at consumer; *storage.SettingsRepository satisfies it).
type SettingsGetter interface {
	GetDefault(key, fallback string) string
}

// AppHandler implements the InSales external-application callbacks:
// install, uninstall, autologin and one-time code exchange for the SPA.
type AppHandler struct {
	installs storage.AppInstallRepositoryInterface
	users    storage.UserRepositoryInterface
	shops    storage.ShopRepositoryInterface
	aiKeys   storage.AIKeyRepositoryInterface
	aes      *auth.AESCipher
	jwt      *auth.JWTManager
	manager  *core.AccountManager

	appKey         string
	secretKey      string
	domain         string
	billingMonthly int // env fallback; server_settings billing_monthly overrides (hot-reload)
	settings       SettingsGetter

	// chargeFn overrides the InSales charge fetch in tests (nil = real API).
	chargeFn func(inst *storage.AppInstall, password string) (map[string]any, error)

	billing  *service.BillingService // триал/тарифы (SetBillingService; nil = выключено)
	emailSvc *email.Service
	codes    *codeStore
	onboard  *onboardStore
}

func NewAppHandler(
	installs storage.AppInstallRepositoryInterface,
	users storage.UserRepositoryInterface,
	shops storage.ShopRepositoryInterface,
	aiKeys storage.AIKeyRepositoryInterface,
	aes *auth.AESCipher,
	jwt *auth.JWTManager,
	manager *core.AccountManager,
	appKey, secretKey, domain string,
	billingMonthly int,
	settings SettingsGetter,
) *AppHandler {
	return &AppHandler{
		installs: installs, users: users, shops: shops, aiKeys: aiKeys,
		aes: aes, jwt: jwt, manager: manager,
		appKey: appKey, secretKey: secretKey, domain: domain,
		billingMonthly: billingMonthly,
		settings:       settings,
		codes:          newCodeStore(),
		onboard:        newOnboardStore(),
	}
}

// billingPrice is the effective monthly price: server_settings override,
// env BILLING_MONTHLY as fallback. 0 = free (gate transparent).
func (h *AppHandler) billingPrice() int {
	return core.BillingMonthly(h.settings, h.billingMonthly)
}

// SetEmailService wires the mailer for link-code emails (tests may skip it).
func (h *AppHandler) SetEmailService(svc *email.Service) {
	h.emailSvc = svc
}

// SetBillingService wires the plan/trial service (nil in tests = trial logic off).
func (h *AppHandler) SetBillingService(b *service.BillingService) {
	h.billing = b
}

func (h *AppHandler) enabled() bool {
	return h.appKey != "" && h.secretKey != ""
}

func appBadRequest(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte("bad request"))
}

// Install handles GET /install?shop=&token=&insales_id=
// password = MD5(token + secret_key); respond 200 only after the password is stored.
func (h *AppHandler) Install(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	shop, token, insalesID := q.Get("shop"), q.Get("token"), q.Get("insales_id")
	if shop == "" || token == "" || insalesID == "" {
		slog.Warn("app install: missing params", "shop", shop, "insales_id", insalesID)
		appBadRequest(w)
		return
	}
	shop = normalizeShopHost(shop)
	if shop == "" {
		appBadRequest(w)
		return
	}

	password := appinstall.InstallPassword(token, h.secretKey)
	enc, err := h.aes.Encrypt(password)
	if err != nil {
		slog.Error("app install: encrypt", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	prev, _ := h.installs.GetByInsalesID(insalesID)
	if prev != nil && prev.Status == "installed" {
		slog.Warn("app install: overwrite existing install", "insales_id", insalesID, "shop", shop)
	}

	inst, err := h.installs.UpsertInstall(insalesID, shop, enc)
	if err != nil {
		slog.Error("app install: upsert", "error", err, "insales_id", insalesID)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// reinstall rotates the password — refresh the shops copy the API client reads,
	// then drop the cached client. Order matters: write first, invalidate last,
	// non-200 on failure so InSales retries instead of diverging rows.
	if inst.ShopID != "" {
		if err := h.shops.UpdateAPIPassword(inst.ShopID, enc); err != nil {
			slog.Error("app install: refresh shop password", "error", err, "insales_id", insalesID, "shop_id", inst.ShopID)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		h.manager.InvalidateShop(inst.ShopID)
	}

	slog.Info("app installed", "insales_id", insalesID, "shop", shop)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// Uninstall handles GET /uninstall?shop=&token=<password>&insales_id=
func (h *AppHandler) Uninstall(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	shop, token, insalesID := q.Get("shop"), q.Get("token"), q.Get("insales_id")
	if shop == "" || token == "" || insalesID == "" {
		appBadRequest(w)
		return
	}

	inst, err := h.installs.GetByInsalesID(insalesID)
	if err != nil {
		slog.Warn("app uninstall: unknown install", "insales_id", insalesID)
		appBadRequest(w)
		return
	}
	password, err := h.aes.Decrypt(inst.APIPasswordEncrypted)
	if err != nil {
		slog.Error("app uninstall: decrypt", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(token)) != 1 {
		slog.Warn("app uninstall: bad token", "insales_id", insalesID)
		appBadRequest(w)
		return
	}

	if inst.ShopID != "" {
		if err := h.shops.Delete(inst.ShopID); err != nil {
			slog.Warn("app uninstall: delete shop", "error", err, "shop_id", inst.ShopID)
		}
		h.manager.InvalidateShop(inst.ShopID)
	}
	if err := h.installs.MarkUninstalled(insalesID); err != nil {
		slog.Error("app uninstall: mark", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	h.notifyShopEvent("shop_unlinked", inst.UserID, normalizeShopHost(shop))

	slog.Info("app uninstalled", "insales_id", insalesID, "shop", normalizeShopHost(shop))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// AppLanding handles GET /app — entry page from the InSales admin «URL входа».
func (h *AppHandler) AppLanding(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	shop, insalesID := normalizeShopHost(q.Get("shop")), q.Get("insales_id")
	if shop == "" || insalesID == "" {
		appBadRequest(w)
		return
	}
	// The install record is the source of truth for the shop host: the query
	// string is attacker-controllable and must never become a redirect target
	// (auto-recovery on session expiry re-enters here from SPA localStorage).
	inst, err := h.installs.GetByInsalesID(insalesID)
	if err != nil || normalizeShopHost(inst.ShopHost) != shop {
		slog.Warn("app landing: shop/install mismatch", "insales_id", insalesID, "shop", shop)
		appBadRequest(w)
		return
	}

	// Always do the InSales round-trip: the SPA JWT lives in localStorage and is
	// invisible to the server, so a shortcut would drop users on a clean browser.
	nonce, err := randomHex(16)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// Cookie binds nonce to the shop — /autologin does not receive shop/insales_id in query.
	http.SetCookie(w, &http.Cookie{
		Name:     "autologin_nonce",
		Value:    nonce + ":" + insalesID,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
	})

	loginURL := fmt.Sprintf("https://%s/autologin", h.domain)
	// https: Secure-куки админки InSales не уезжают на http-хоп — InSales требует повторный вход (docs/dev/02:79).
	target := fmt.Sprintf("https://%s/admin/applications/%s/login?token=%s&login=%s",
		shop, h.appKey, nonce, loginURL)
	http.Redirect(w, r, target, http.StatusFound) // #nosec G710 -- host from normalizeShopHost (strict host[:port]); InSales install protocol redirect
}

// Autologin handles GET /autologin?token3=&user_email=&user_name=&user_id=&email_сonfirmed=
func (h *AppHandler) Autologin(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		http.NotFound(w, r)
		return
	}
	cookie, err := r.Cookie("autologin_nonce")
	if err != nil {
		slog.Warn("app autologin: no nonce cookie")
		appBadRequest(w)
		return
	}
	nonce, insalesID, ok := strings.Cut(cookie.Value, ":")
	if !ok || nonce == "" || insalesID == "" {
		appBadRequest(w)
		return
	}

	// Lazy TTL sweep BEFORE reading the install — a stale pending_link must be
	// gone before the branches below see user_id (anti-takeover, critic #1).
	h.purgeStalePendingLinks()
	inst, err := h.installs.GetByInsalesID(insalesID)
	if err != nil {
		slog.Warn("app autologin: unknown install", "insales_id", insalesID)
		appBadRequest(w)
		return
	}
	password, err := h.aes.Decrypt(inst.APIPasswordEncrypted)
	if err != nil {
		slog.Error("app autologin: decrypt", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	// InSales docs use a Cyrillic «с» in email_сonfirmed — accept both spellings.
	emailConfirmed := q.Get("email_confirmed")
	if emailConfirmed == "" {
		emailConfirmed = q.Get("email_сonfirmed")
	}
	userEmail, userName, userID := q.Get("user_email"), q.Get("user_name"), q.Get("user_id")
	token3 := q.Get("token3")

	if token3 != "" {
		if !appinstall.ValidateToken3(nonce, userEmail, userName, userID, emailConfirmed, password, token3) {
			slog.Warn("app autologin: bad token3", "insales_id", insalesID)
			appBadRequest(w)
			return
		}
		if emailConfirmed != "true" {
			slog.Warn("app autologin: email not confirmed", "insales_id", insalesID)
			http.Error(w, "email not confirmed", http.StatusForbidden)
			return
		}
	} else if token := q.Get("token"); token != "" {
		// Short vendor format (?token=MD5(nonce+password)) carries no user identity —
		// usable only for an install already bound to a user.
		if inst.UserID == "" || subtle.ConstantTimeCompare([]byte(strings.ToLower(token)),
			[]byte(appinstall.NoncePasswordMD5(nonce, password))) != 1 {
			slog.Warn("app autologin: short token without user binding", "insales_id", insalesID)
			appBadRequest(w)
			return
		}
		userEmail, userName = "", ""
	} else {
		slog.Warn("app autologin: no token3/token", "insales_id", insalesID)
		appBadRequest(w)
		return
	}

	// Expire the nonce — single use (cookie-only; replay window 300s accepted by design).
	http.SetCookie(w, &http.Cookie{Name: "autologin_nonce", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})

	existing, err := h.users.GetByEmail(userEmail)
	if err == nil && existing != nil {
		switch {
		case inst.UserID == existing.ID:
			// Install already bound to this user: no password prompt, no duplicate
			// shop/key — provisionUserAndShop is idempotent (recreates shop after
			// uninstall, reuses it otherwise; rawKey is "" when nothing is created).
			user, rawKey, connName, perr := h.provisionUserAndShop(inst, userEmail, userName)
			if perr != nil {
				slog.Error("app autologin: re-provision", "error", perr, "insales_id", insalesID)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if h.billingPrice() > 0 {
				if berr := h.syncBilling(inst, password); berr != nil {
					slog.Warn("app autologin: billing check skipped", "error", berr, "insales_id", insalesID)
				}
			}
			code, cerr := h.onboard.issue(user.ID, rawKey, connName)
			if cerr != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			slog.Info("app autologin: returning user", "insales_id", insalesID, "user_id", user.ID)
			if terr := h.installs.TouchAutologin(insalesID); terr != nil {
				slog.Warn("app autologin: touch autologin", "error", terr, "insales_id", insalesID)
			}
			redirectOnboarding(w, r, code, inst.ShopHost, insalesID)
			return
		case inst.UserID != "" && inst.UserID != existing.ID:
			// Email reassigned to another account — never rewrite ownership.
			slog.Warn("app autologin: user conflict, refusing link", "insales_id", insalesID,
				"inst_user_id", inst.UserID, "email_user_id", existing.ID)
			http.Redirect(w, r, "/onboarding?conflict=1", http.StatusFound)
			return
		default:
			// Anti-takeover: never issue a session for a pre-existing account.
			if err := h.installs.SetPendingLink(insalesID, existing.ID); err != nil {
				slog.Error("app autologin: pending link", "error", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			slog.Info("app autologin: pending link to existing user", "insales_id", insalesID, "user_id", existing.ID)
			http.Redirect(w, r, "/login?pending_install="+url.QueryEscape(insalesID), http.StatusFound) // #nosec G710 -- фиксированный путь /login; insalesID — query-escaped значение
			return
		}
	}

	user, rawKey, connName, err := h.provisionUserAndShop(inst, userEmail, userName)
	if err != nil {
		slog.Error("app autologin: provision", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Billing never blocks login: the status feeds the UI banner and the MCP
	// gate. Charge check failure only delays the check to the lazy TTL retry.
	if h.billingPrice() > 0 {
		if berr := h.syncBilling(inst, password); berr != nil {
			slog.Warn("app autologin: billing check skipped", "error", berr, "insales_id", insalesID)
		}
	}

	code, err := h.onboard.issue(user.ID, rawKey, connName)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// Session is issued (new user or short-token branch) — stamp the entry shop.
	if terr := h.installs.TouchAutologin(insalesID); terr != nil {
		slog.Warn("app autologin: touch autologin", "error", terr, "insales_id", insalesID)
	}
	redirectOnboarding(w, r, code, inst.ShopHost, insalesID)
}

// redirectOnboarding hands the one-time code to the SPA via HttpOnly cookie —
// never in the URL (browser history / proxy logs / Referer must not see it).
// shop/insales_id ride along so the SPA can persist the re-entry point for
// auto-recovery after JWT expiry (they are public — already in the entry URL).
func redirectOnboarding(w http.ResponseWriter, r *http.Request, code, shopHost, insalesID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "mcp_onboarding",
		Value:    code,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   120,
	})
	target := "/onboarding?shop=" + url.QueryEscape(shopHost) + "&insales_id=" + url.QueryEscape(insalesID)
	http.Redirect(w, r, target, http.StatusFound)
}

// Me serves GET /api/me — footer backlink data for the SPA: the InSales shop
// host of the current user ("" = not an InSales user, no backlink shown).
func (h *AppHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(auth.UserIDKey).(string)
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	host := ""
	if h.enabled() {
		_, impersonated := r.Context().Value(auth.ImpersonatorIDKey).(string)
		loaded, err := h.installs.GetInstalledShopHostByUser(r.Context(), userID, impersonated)
		if err != nil {
			slog.Error("me: get shop host", "error", err, "user_id", userID)
		} else {
			host = loaded
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"insales_shop_host": host})
}

// ExchangeCode handles POST /api/exchange-code — swaps the one-time code for a JWT (+ fresh MCP key).
// The code arrives in the mcp_onboarding cookie (SPA autologin handoff) or in the
// request body (fallback for cached SPA builds); it is never carried in a URL.
func (h *AppHandler) ExchangeCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // body is optional
	code := req.Code
	if code == "" {
		if c, err := r.Cookie("mcp_onboarding"); err == nil {
			code = c.Value
		}
	}
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	userID, rawKey, connName, ok := h.onboard.take(code)
	if !ok {
		// 400, не 401: у эндпоинта нет сессионной авторизации, а SPA-обработчик 401
		// сносит живую сессию при перезагрузке /onboarding (сгоревший код).
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or expired code"})
		return
	}
	// Consume the handoff cookie even on later failures — the code is already burned.
	http.SetCookie(w, &http.Cookie{Name: "mcp_onboarding", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	user, err := h.users.GetByID(userID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid code"})
		return
	}
	token, err := h.jwt.GenerateToken(user.ID, user.Nickname, user.Role, user.TokenVersion)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token, "user_id": user.ID, "nickname": user.Nickname, "role": user.Role,
		"api_key": rawKey, "connection_name": connName, "require_password_change": user.RequirePasswordChange,
	})
}

// LinkPending handles POST /api/shops/link-pending — completes hybrid link after login.
func (h *AppHandler) LinkPending(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(auth.UserIDKey).(string)
	var req struct {
		InsalesID string `json:"insales_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InsalesID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	inst, err := h.installs.GetByInsalesID(req.InsalesID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "установка не найдена"})
		return
	}
	if inst.Status != "pending_link" || inst.UserID != userID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "привязка недоступна"})
		return
	}
	_, rawKey, connName, err := h.provisionUserAndShop(inst, "", "")
	if err != nil {
		slog.Error("link pending: provision", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "linked", "api_key": rawKey, "connection_name": connName})
}

// LinkCodeSend handles POST /api/link-code/send — шлёт одноразовый код привязки
// на e-mail существующего аккаунта (anti-takeover: proof-of-inbox вместо пароля).
func (h *AppHandler) LinkCodeSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InsalesID string `json:"insales_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InsalesID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	// Ответы generic — не раскрываем состояние установки/аккаунта.
	generic := map[string]any{"message": "Если магазин ожидает привязки, код отправлен."}
	h.purgeStalePendingLinks()
	inst, err := h.installs.GetByInsalesID(req.InsalesID)
	if err != nil || inst.Status != "pending_link" || inst.UserID == "" {
		writeJSON(w, http.StatusOK, generic)
		return
	}
	user, err := h.users.GetByID(inst.UserID)
	if err != nil || user.Email == "" {
		writeJSON(w, http.StatusOK, generic)
		return
	}
	code, err := h.codes.issue("link:" + req.InsalesID)
	if err != nil {
		if err == ErrCodeCooldown {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Слишком часто. Попробуйте позже."})
			return
		}
		slog.Error("link code: issue", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if h.emailSvc != nil {
		go func() {
			if err := h.emailSvc.SendTemplate(context.Background(), "login_code", user.Email,
				map[string]any{"Name": user.Nickname, "Code": code}); err != nil {
				slog.Error("link code: send email", "error", err, "insales_id", req.InsalesID)
			}
		}()
	}
	generic["email"] = maskEmail(user.Email)
	writeJSON(w, http.StatusOK, generic)
}

// LinkCodeVerify handles POST /api/link-code/verify — проверяет код, отзывает
// прежние учётные данные аккаунта (seize) и провизионит магазин под ним.
func (h *AppHandler) LinkCodeVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InsalesID string `json:"insales_id"`
		Code      string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InsalesID == "" || req.Code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	// Burn the code only after the rest of the request validates — a failed
	// lookup must not destroy a user's valid code.
	inst, err := h.installs.GetByInsalesID(req.InsalesID)
	if err != nil || inst.Status != "pending_link" || inst.UserID == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "привязка недоступна"})
		return
	}
	user, err := h.users.GetByID(inst.UserID)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "привязка недоступна"})
		return
	}
	if err := h.codes.verify("link:"+req.InsalesID, req.Code); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный или истёкший код"})
		return
	}
	// Инвариант (вариант B): пароль ставит только владелец ящика (при верификации),
	// поэтому верифицированный аккаунт при привязке НЕ трогаем. «Мёртвый» аккаунт
	// (неподтверждённая регистрация — пароля нет/он чужой) — отзываем и просим
	// задать свой.
	requireChange := !user.EmailVerified
	if requireChange {
		hash, err := bcrypt.GenerateFromPassword([]byte(randomPassword()), bcrypt.DefaultCost)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if _, err := h.users.UpdatePassword(user.ID, string(hash)); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if err := h.users.UpdateRequirePasswordChange(user.ID, true); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if err := h.users.ClearResetTokens(user.ID); err != nil {
			slog.Warn("link code: clear reset tokens", "error", err, "user_id", user.ID)
		}
	}
	// Код пришёл на ящик аккаунта — это и есть proof-of-inbox: снимаем гейт.
	if err := h.users.UpdateEmailVerified(user.ID, true); err != nil {
		slog.Error("link code: set email verified", "error", err, "user_id", user.ID)
	}
	_, rawKey, connName, err := h.provisionUserAndShop(inst, "", "")
	if err != nil {
		slog.Error("link code: provision", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	code, err := h.onboard.issue(user.ID, rawKey, connName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	slog.Info("app link: verified by email code", "insales_id", req.InsalesID, "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "require_password_change": requireChange})
}

// --- provisioning helpers ---

// userExempt — компед-владелец (users.billing_exempt): синк биллинга пропускается.
func (h *AppHandler) userExempt(userID string) bool {
	if userID == "" {
		return false
	}
	u, err := h.users.GetByID(userID)
	return err == nil && u.BillingExempt
}

// provisionUserAndShop creates (or reuses) the user, upserts the shop and a shop-bound MCP key.
// email/userName are only used when creating a new user (empty on link-pending path).

// ensureRecurringCharge creates or re-checks the singleton RecurringApplicationCharge.
// Returns the raw charge map for core.MapCharge.
func (h *AppHandler) ensureRecurringCharge(inst *storage.AppInstall, password string) (map[string]any, error) {
	client, err := insales.NewClient(inst.ShopHost, h.appKey, password)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()

	existing, err := client.GetRecurringApplicationCharge(ctx, "")
	if err == nil && existing != nil {
		if m, ok := existing.(map[string]any); ok {
			return m, nil
		}
	}

	charge, err := client.CreateRecurringApplicationCharge(ctx, map[string]any{
		"monthly": h.billingPrice(),
	})
	if err != nil {
		return nil, fmt.Errorf("create recurring charge: %w", err)
	}
	m, _ := charge.(map[string]any)
	return m, nil
}

// syncBilling refreshes the charge state at login — at most once per TTL window.
// Never blocks login: on failure the shop is marked unknown for a fast lazy retry.
func (h *AppHandler) syncBilling(inst *storage.AppInstall, password string) error {
	if h.billingPrice() <= 0 || inst.ShopID == "" {
		return nil
	}
	// Компед-пользователь: биллинг-синк пропускаем целиком — иначе
	// NeedsBillingRefresh → ensureRecurringCharge создаст реальный charge.
	if h.userExempt(inst.UserID) {
		return nil
	}
	shop, err := h.shops.GetByID(inst.ShopID)
	if err != nil {
		return err
	}
	// Триал один на магазин (якорь — app_installs.insales_id): первый charge — с
	// trial 7д. Ошибка не блокирует вход — воркер/ленивый TTL повторят.
	if h.billing != nil && !shop.TrialUsed {
		if _, terr := h.billing.EnsureTrial(context.Background(), shop.ID, time.Now()); terr != nil {
			slog.Warn("app autologin: ensure trial skipped", "error", terr, "insales_id", inst.InsalesID)
		}
		if shop, err = h.shops.GetByID(inst.ShopID); err != nil {
			return err
		}
	}
	if !core.NeedsBillingRefresh(shop, time.Now()) {
		return nil
	}
	fetch := h.ensureRecurringCharge
	if h.chargeFn != nil {
		fetch = h.chargeFn
	}
	charge, err := fetch(inst, password)
	if err != nil {
		// keep the gate fail-open and retry lazily within the hour
		if uerr := h.shops.UpdateBillingStatus(inst.ShopID, core.BillingUnknown, nil, ""); uerr != nil {
			return uerr
		}
		return err
	}
	status, until, payURL := core.MapCharge(charge, time.Now())
	if err := h.shops.UpdateBillingStatus(inst.ShopID, status, until, payURL); err != nil {
		return err
	}
	if m := service.ChargeMonthly(charge); m > 0 {
		_ = h.shops.UpdateChargeMonthly(inst.ShopID, m)
	}
	return nil
}

func (h *AppHandler) provisionUserAndShop(inst *storage.AppInstall, email, userName string) (*storage.User, string, string, error) {
	userID := inst.UserID
	if userID == "" {
		nickname := uniqueNickname(userName, email)
		hash, err := bcrypt.GenerateFromPassword([]byte(randomPassword()), bcrypt.DefaultCost)
		if err != nil {
			return nil, "", "", err
		}
		user, err := h.users.Create(nickname, email, "", "", "", string(hash))
		if err != nil {
			return nil, "", "", fmt.Errorf("create user: %w", err)
		}
		if err := h.users.UpdateRequirePasswordChange(user.ID, true); err != nil {
			slog.Warn("require_password_change", "error", err)
		}
		userID = user.ID
	}

	shop, rawKey, connName := inst.ShopID, "", ""
	if shop != "" {
		// Returning user / already provisioned — reuse shop, don't mint another key.
		existing, err := h.shops.GetByID(shop)
		if err != nil {
			return nil, "", "", fmt.Errorf("get shop: %w", err)
		}
		// Self-heal: a wiped shop password can be restored from the install copy.
		if existing.APIPasswordEncrypted == "" && inst.APIPasswordEncrypted != "" {
			if err := h.shops.UpdateAPIPassword(shop, inst.APIPasswordEncrypted); err != nil {
				return nil, "", "", fmt.Errorf("restore shop password: %w", err)
			}
			h.manager.InvalidateShop(shop)
		}
	} else {
		created, err := h.shops.Create(userID, inst.ShopHost, inst.ShopHost, h.appKey, inst.APIPasswordEncrypted, true, false, false, false)
		if err != nil {
			return nil, "", "", fmt.Errorf("create shop: %w", err)
		}
		shop = created.ID
		key, keyHash, err := auth.GenerateAPIKey()
		if err != nil {
			return nil, "", "", err
		}
		minted, err := h.aiKeys.CreateForShop(userID, shop, keyHash, "InSales: "+inst.ShopHost)
		if err != nil {
			return nil, "", "", fmt.Errorf("create ai key: %w", err)
		}
		connName = uniqueKeyConnectionName(h.aiKeys, userID, core.Slugify(inst.ShopHost), "")
		if err := h.aiKeys.UpdateConnectionName(minted.ID, connName); err != nil {
			return nil, "", "", fmt.Errorf("set connection name: %w", err)
		}
		if err := h.installs.LinkShop(inst.InsalesID, userID, shop); err != nil {
			return nil, "", "", err
		}
		rawKey = key
	}
	user, err := h.users.GetByID(userID)
	if err != nil {
		return nil, "", "", err
	}
	inst.ShopID = shop // LinkShop writes DB only — keep the in-memory install in sync
	if rawKey != "" {  // a new shop+key was created — a real link event, not a plain login
		h.notifyShopEvent("shop_linked", userID, inst.ShopHost)
	}
	return user, rawKey, connName, nil
}

// notifyShopEvent sends a best-effort shop link/unlink notification (NIST):
// a mail failure must never break the install/uninstall flow.
func (h *AppHandler) notifyShopEvent(tmpl, userID, shopHost string) {
	if h.emailSvc == nil || userID == "" {
		return
	}
	user, err := h.users.GetByID(userID)
	if err != nil || user.Email == "" {
		return
	}
	go func() {
		data := map[string]any{"Name": user.Nickname, "Shop": shopHost, "Date": time.Now().Format("02.01.2006 15:04")}
		if err := h.emailSvc.SendTemplate(context.Background(), tmpl, user.Email, data); err != nil {
			slog.Warn("shop event email", "template", tmpl, "error", err, "user_id", userID)
		}
	}()
}

// --- helpers ---

func (h *AppHandler) purgeStalePendingLinks() {
	if n, err := h.installs.PurgeStalePendingLink(48 * 3600); err != nil {
		slog.Warn("purge stale pending links", "error", err)
	} else if n > 0 {
		slog.Info("purge stale pending links", "count", n)
	}
}

func normalizeShopHost(shop string) string {
	shop = strings.TrimSpace(strings.ToLower(shop))
	shop = strings.TrimPrefix(shop, "https://")
	shop = strings.TrimPrefix(shop, "http://")
	shop = strings.TrimSuffix(shop, "/")
	if shop == "" || strings.ContainsAny(shop, " ?#&\t\n/\\@") {
		return ""
	}
	if !shopHostRe.MatchString(shop) {
		return ""
	}
	return shop
}

// shopHostRe accepts strict host[:port] labels only — the value later lands in a
// redirect URL, so path/userinfo/query smuggle characters must never pass.
var shopHostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:\d{1,5})?$`)

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomPassword() string {
	s, _ := randomHex(16)
	return "!" + s + "Aa1"
}

func uniqueNickname(userName, email string) string {
	base := strings.TrimSpace(userName)
	if base == "" {
		base = strings.SplitN(email, "@", 2)[0]
	}
	base = strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, base)
	if base == "" {
		base = "user"
	}
	// uniqueness is enforced by DB; suffix reduces collisions on create
	suffix, _ := randomHex(3)
	return base + "-" + suffix[:5]
}
