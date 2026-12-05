package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJWTMiddleware_PassesImpersonatorID(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)

	token, _ := mgr.GenerateTokenWithImpersonator("user-1", "user1", "user", 0, "admin-1")

	var gotUserID, gotImpersonatorID string
	var hasImpersonator bool

	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, _ = r.Context().Value(UserIDKey).(string)
		gotImpersonatorID, hasImpersonator = r.Context().Value(ImpersonatorIDKey).(string)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if gotUserID != "user-1" {
		t.Errorf("expected UserID 'user-1', got '%s'", gotUserID)
	}
	if !hasImpersonator {
		t.Error("expected ImpersonatorID in context")
	}
	if gotImpersonatorID != "admin-1" {
		t.Errorf("expected ImpersonatorID 'admin-1', got '%s'", gotImpersonatorID)
	}
}

func TestJWTMiddleware_NoImpersonatorID(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)

	token, _ := mgr.GenerateToken("user-1", "user1", "user", 0)

	var hasImpersonator bool

	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasImpersonator = r.Context().Value(ImpersonatorIDKey).(string)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if hasImpersonator {
		t.Error("expected no ImpersonatorID in context for regular token")
	}
}

func TestJWTMiddleware_EmptyImpersonatorID(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)

	token, _ := mgr.GenerateTokenWithImpersonator("user-1", "user1", "user", 0, "")

	var hasImpersonator bool

	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasImpersonator = r.Context().Value(ImpersonatorIDKey).(string)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if hasImpersonator {
		t.Error("expected no ImpersonatorID in context for empty impersonator_id")
	}
}

func TestJWTMiddleware_MissingToken(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)

	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestJWTMiddleware_InvalidToken(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)

	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestRequireRole_ImpersonatedUser(t *testing.T) {
	handler := RequireRole("admin", "super_admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := req.Context()
	ctx = context.WithValue(ctx, RoleKey, "user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for user role, got %d", w.Code)
	}
}

func TestNoStoreMiddleware(t *testing.T) {
	handler := NoStoreMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/shops", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control: got %q, want %q", got, "no-store")
	}
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// 401 обязан быть JSON с WWW-Authenticate challenge; 403 — JSON без challenge (F9).
func TestAuthErrorHeaders(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)
	handler := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/mcp", nil))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if h := w.Header().Get("WWW-Authenticate"); !strings.HasPrefix(h, "Bearer") {
		t.Errorf("WWW-Authenticate = %q, want Bearer challenge", h)
	}

	roleHandler := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))
	w = httptest.NewRecorder()
	roleHandler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("403 Content-Type = %q, want application/json", ct)
	}
	if h := w.Header().Get("WWW-Authenticate"); h != "" {
		t.Errorf("403 must not carry WWW-Authenticate, got %q", h)
	}
}

// 401 с RFC 9728 resource_metadata, когда он включён (F10).
func TestAuthErrorHeaders_ResourceMetadata(t *testing.T) {
	SetResourceMetadataURL("https://mcp-is.ru/.well-known/oauth-protected-resource/mcp")
	t.Cleanup(func() { SetResourceMetadataURL("") })

	mgr := NewJWTManager("test-secret", time.Hour)
	h := JWTMiddleware(mgr, activeUserChecker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/mcp", nil))

	got := w.Header().Get("WWW-Authenticate")
	if !strings.Contains(got, `resource_metadata="https://mcp-is.ru/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("WWW-Authenticate = %q, want resource_metadata", got)
	}
	if !strings.HasPrefix(got, "Bearer ") {
		t.Errorf("challenge must stay Bearer: %q", got)
	}
}

// activeUserChecker — стаб: все пользователи активны, token_version = 0.
var activeUserChecker UserChecker = func(ctx context.Context, userID string) (int, bool, error) {
	return 0, true, nil
}

// Токен, выпущенный до смены пароля (ver < текущего), обязан получить 401.
func TestJWTMiddleware_RevokedByVersion(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)
	token, _ := mgr.GenerateToken("user-1", "user1", "user", 1)

	checker := UserChecker(func(ctx context.Context, userID string) (int, bool, error) {
		return 2, true, nil // в БД ver=2, в токене ver=1
	})
	handler := JWTMiddleware(mgr, checker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for stale token version, got %d", w.Code)
	}
}

// Заблокированный пользователь (is_active=false) не проходит даже с валидным ver.
func TestJWTMiddleware_BlockedUser(t *testing.T) {
	mgr := NewJWTManager("test-secret", 24*time.Hour)
	token, _ := mgr.GenerateToken("user-1", "user1", "user", 0)

	checker := UserChecker(func(ctx context.Context, userID string) (int, bool, error) {
		return 0, false, nil
	})
	handler := JWTMiddleware(mgr, checker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for blocked user, got %d", w.Code)
	}
}

// Клиентский X-Request-ID принимается только валидированным; мусор заменяется.
func TestRequestIDMiddleware_Sanitized(t *testing.T) {
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	// Валидный ID — отражается как есть.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if got := w.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Errorf("valid request id: got %q", got)
	}

	// Инъекция/мусор — заменяется сгенерированным (32 hex-символа).
	for _, bad := range []string{"id with spaces", "line1\nline2", strings.Repeat("x", 65)} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", bad)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		got := w.Header().Get("X-Request-ID")
		if got == bad || len(got) != 32 {
			t.Errorf("bad request id %q: expected generated 32-hex, got %q", bad, got)
		}
	}

	// Подчёркивание не входит в разрешённый набор — заменяется.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc_123")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if got := w.Header().Get("X-Request-ID"); got == "abc_123" {
		t.Error("underscore id must be replaced with generated one")
	}
}
