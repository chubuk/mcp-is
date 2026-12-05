package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiter_AllowsWithinLimit(t *testing.T) {
	rl := NewRateLimiter(3, 1*time.Minute, nil)

	if !rl.isAllowed("ip1") {
		t.Error("request 1 should be allowed")
	}
	if !rl.isAllowed("ip1") {
		t.Error("request 2 should be allowed")
	}
	if !rl.isAllowed("ip1") {
		t.Error("request 3 should be allowed")
	}
}

func TestRateLimiterBlocksOverLimit(t *testing.T) {
	rl := NewRateLimiter(2, 1*time.Minute, nil)

	rl.isAllowed("ip2")
	rl.isAllowed("ip2")

	if rl.isAllowed("ip2") {
		t.Error("request 3 should be blocked")
	}
}

func TestRateLimiter_SeparateKeys(t *testing.T) {
	rl := NewRateLimiter(2, 1*time.Minute, nil)

	rl.isAllowed("ip-a")
	rl.isAllowed("ip-a")
	rl.isAllowed("ip-b")

	if rl.isAllowed("ip-a") {
		t.Error("ip-a should be blocked after 2 requests")
	}
	if !rl.isAllowed("ip-b") {
		t.Error("ip-b should still be allowed (only 1 request)")
	}
}

func TestRateLimiter_WindowExpiry(t *testing.T) {
	rl := NewRateLimiter(1, 10*time.Millisecond, nil)

	rl.isAllowed("ip3")
	rl.isAllowed("ip3")

	time.Sleep(15 * time.Millisecond)

	if !rl.isAllowed("ip3") {
		t.Error("request should be allowed after window expiry")
	}
}

func TestRateLimiter_MiddlewareBlocks(t *testing.T) {
	rl := NewRateLimiter(1, 1*time.Minute, nil)

	called := false
	handler := rl.Middleware(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	w1 := httptest.NewRecorder()
	handler(w1, req)
	if !called {
		t.Error("first request should pass through")
	}

	called = false
	w2 := httptest.NewRecorder()
	handler(w2, req)
	if called {
		t.Error("second request should be blocked")
	}
	if w2.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", w2.Code)
	}
}

// Клиент не из доверенной сети не может сменить ключ лимитера поддельным XFF.
func TestRateLimiter_UntrustedXFFIgnored(t *testing.T) {
	trusted, err := ParseTrustedProxies([]string{"127.0.0.0/8"})
	if err != nil {
		t.Fatalf("ParseTrustedProxies: %v", err)
	}
	rl := NewRateLimiter(1, 1*time.Minute, trusted)

	handler := rl.Middleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mkReq := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		req.RemoteAddr = "1.2.3.4:1234" // не доверенный
		req.Header.Set("X-Forwarded-For", "9.9.9.9")
		return req
	}

	w1 := httptest.NewRecorder()
	handler(w1, mkReq())
	w2 := httptest.NewRecorder()
	handler(w2, mkReq())
	if w2.Code != http.StatusTooManyRequests {
		t.Errorf("spoofed XFF must not reset the limit key: got %d, want 429", w2.Code)
	}
}

// Запрос через доверенный nginx: ключ лимитера — последний элемент XFF.
func TestRateLimiter_TrustedProxyUsesXFF(t *testing.T) {
	trusted, err := ParseTrustedProxies(nil) // дефолт включает 127.0.0.0/8
	if err != nil {
		t.Fatalf("ParseTrustedProxies: %v", err)
	}
	rl := NewRateLimiter(1, 1*time.Minute, trusted)

	handler := rl.Middleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mkReq := func(xff string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		req.RemoteAddr = "127.0.0.1:5555" // nginx; реальный IP он добавляет в XFF последним
		req.Header.Set("X-Forwarded-For", xff)
		return req
	}

	// Клиент прислал поддельный XFF, nginx дописал его реальный IP.
	w1 := httptest.NewRecorder()
	handler(w1, mkReq("9.9.9.9, 203.0.113.7"))
	if w1.Code != http.StatusOK {
		t.Errorf("proxied client should pass, got %d", w1.Code)
	}

	w2 := httptest.NewRecorder()
	handler(w2, mkReq("9.9.9.9, 203.0.113.7"))
	if w2.Code != http.StatusTooManyRequests {
		t.Errorf("same proxied client should be limited, got %d", w2.Code)
	}

	// Другой клиент за тем же nginx — отдельный бакет.
	w3 := httptest.NewRecorder()
	handler(w3, mkReq("198.51.100.9"))
	if w3.Code != http.StatusOK {
		t.Errorf("different proxied client should pass, got %d", w3.Code)
	}
}

func TestParseTrustedProxies_DefaultsAndErrors(t *testing.T) {
	def, err := ParseTrustedProxies(nil)
	if err != nil || len(def) == 0 {
		t.Fatalf("default trusted proxies: len=%d err=%v", len(def), err)
	}
	if _, err := ParseTrustedProxies([]string{"not-a-cidr"}); err == nil {
		t.Error("expected error for invalid CIDR")
	}
}
