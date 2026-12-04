package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chubuk/mcp-is/internal/auth"
	"github.com/chubuk/mcp-is/internal/storage"
)

func setupShopHandler() (*ShopHandler, *mockShopRepo) {
	repo := newMockShopRepo()
	aiKeyRepo := newMockAIKeyRepo()
	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	return NewShopHandler(repo, aiKeyRepo, aes, nil, &fixedPlanSource{}, 20), repo
}

func withUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, auth.UserIDKey, userID)
}

func TestShopCreate_Success(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{
		Name:        "Мой магазин",
		ShopURL:     "myshop.myinsales.ru",
		APIKeyID:    "key123",
		APIPassword: strPtr("secret"),
		IsDefault:   true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp ShopResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.ID == "" {
		t.Error("expected shop ID")
	}
	if resp.ShopURL != "myshop.myinsales.ru" {
		t.Errorf("expected shop_url 'myshop.myinsales.ru', got '%s'", resp.ShopURL)
	}
}

func TestShopCreate_MissingFields(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{ShopURL: "url"})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// Regression: Create used to drop pdn_enabled (INSERT omitted the column).
func TestShopCreate_PDNEnabledPersists(t *testing.T) {
	h, repo := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{
		Name:        "qa-pdn-shop",
		ShopURL:     "qa-pdn.myinsales.ru",
		APIKeyID:    "k",
		APIPassword: strPtr("p"),
		PDNEnabled:  true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()
	h.Create(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var resp ShopResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if !resp.PDNEnabled {
		t.Fatal("response pdn_enabled=false, want true")
	}
	got, err := repo.GetByID(resp.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if !got.PDNEnabled {
		t.Fatal("stored pdn_enabled=false, want true")
	}
}

func TestShopCreate_EncryptsPassword(t *testing.T) {
	h, repo := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{
		Name:        "Тестовый",
		ShopURL:     "test.myinsales.ru",
		APIKeyID:    "key",
		APIPassword: strPtr("my-password"),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Create(w, req)

	shops, _ := repo.ListByUserID("user-1")
	if len(shops) != 1 {
		t.Fatalf("expected 1 shop, got %d", len(shops))
	}
	if shops[0].APIPasswordEncrypted == "my-password" {
		t.Error("password should be encrypted, not plaintext")
	}
}

func TestShopUpdate_EmptyPassClears_OmittedKeeps(t *testing.T) {
	h, repo := setupShopHandler()
	shop, _ := repo.Create("user-1", "Тестовый", "test.myinsales.ru", "key", "enc-old", false, false, false, false)

	// omitted api_password → keep
	keep := strPtr("новое имя")
	body, _ := json.Marshal(map[string]any{"name": *keep})
	req := httptest.NewRequest(http.MethodPut, "/api/shops/"+shop.ID, bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	req.SetPathValue("id", shop.ID)
	w := httptest.NewRecorder()
	h.Update(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("keep: status = %d body=%s", w.Code, w.Body.String())
	}
	got, _ := repo.GetByID(shop.ID)
	if got.APIPasswordEncrypted != "enc-old" {
		t.Errorf("omitted pass must keep existing, got %q", got.APIPasswordEncrypted)
	}

	// empty api_password → clear
	body, _ = json.Marshal(map[string]any{"name": "Тестовый", "api_password": ""})
	req = httptest.NewRequest(http.MethodPut, "/api/shops/"+shop.ID, bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	req.SetPathValue("id", shop.ID)
	w = httptest.NewRecorder()
	h.Update(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("clear: status = %d body=%s", w.Code, w.Body.String())
	}
	got, _ = repo.GetByID(shop.ID)
	if got.APIPasswordEncrypted != "" {
		t.Errorf("empty pass must clear, got %q", got.APIPasswordEncrypted)
	}
}

func TestShopList_Success(t *testing.T) {
	h, repo := setupShopHandler()

	repo.Create("user-1", "Магазин 1", "shop1.ru", "k1", "enc1", true, false, false, false)
	repo.Create("user-1", "Магазин 2", "shop2.ru", "k2", "enc2", false, false, false, false)

	req := httptest.NewRequest(http.MethodGet, "/api/shops", nil)
	ctx := withUserID(req.Context(), "user-1")
	ctx = context.WithValue(ctx, auth.RoleKey, "user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	h.List(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]any
	json.NewDecoder(w.Body).Decode(&result)
	items := result["items"].([]any)
	if len(items) != 2 {
		t.Errorf("expected 2 shops, got %d", len(items))
	}
}

func TestShopList_IncludesCapabilities(t *testing.T) {
	h, repo := setupShopHandler()
	shop, _ := repo.Create("user-1", "Магазин", "shop1.ru", "k1", "enc1", true, false, false, false)
	snap := `{"credentials_ok":true,"domains":{"orders":{"status":"denied","since":"2026-11-01T10:00:00Z","source":"probe"}}}`
	if err := repo.UpdateCapabilities(shop.ID, snap, nil); err != nil {
		t.Fatalf("UpdateCapabilities: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/shops", nil)
	ctx := withUserID(req.Context(), "user-1")
	ctx = context.WithValue(ctx, auth.RoleKey, "user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("got %d", w.Code)
	}
	var result map[string]any
	json.NewDecoder(w.Body).Decode(&result)
	item := result["items"].([]any)[0].(map[string]any)
	if item["capabilities"] != snap {
		t.Errorf("item capabilities = %v, want %s", item["capabilities"], snap)
	}
}

func TestShopList_Empty(t *testing.T) {
	h, _ := setupShopHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/shops", nil)
	ctx := withUserID(req.Context(), "user-nobody")
	ctx = context.WithValue(ctx, auth.RoleKey, "user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	h.List(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp []ShopResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp) != 0 {
		t.Errorf("expected 0 shops, got %d", len(resp))
	}
}

func TestShopUpdate_Success(t *testing.T) {
	h, repo := setupShopHandler()

	shop, _ := repo.Create("user-1", "Старое имя", "old.ru", "k1", "enc1", false, false, false, false)

	body, _ := json.Marshal(ShopRequest{
		Name:     "Новое имя",
		ShopURL:  "new.ru",
		APIKeyID: "k2",
	})
	req := httptest.NewRequest(http.MethodPut, "/api/shops/"+shop.ID, bytes.NewReader(body))
	req.SetPathValue("id", shop.ID)
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Update(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestShopUpdate_NotFound(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{Name: "Test", ShopURL: "x"})
	req := httptest.NewRequest(http.MethodPut, "/api/shops/nonexistent", bytes.NewReader(body))
	req.SetPathValue("id", "nonexistent")
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Update(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestShopDelete_Success(t *testing.T) {
	h, repo := setupShopHandler()

	shop, _ := repo.Create("user-1", "Удаляемый", "del.ru", "k", "enc", false, false, false, false)

	req := httptest.NewRequest(http.MethodDelete, "/api/shops/"+shop.ID, nil)
	req.SetPathValue("id", shop.ID)
	w := httptest.NewRecorder()

	h.Delete(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestTestConnection_MissingFields(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(TestConnectionRequest{ShopURL: "test.ru"})
	req := httptest.NewRequest(http.MethodPost, "/api/shops/test-connection", bytes.NewReader(body))
	w := httptest.NewRecorder()

	h.TestConnection(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}

	var resp TestConnectionResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.Error == "" {
		t.Error("expected error message")
	}
}

func TestTestConnection_InvalidJSON(t *testing.T) {
	h, _ := setupShopHandler()

	req := httptest.NewRequest(http.MethodPost, "/api/shops/test-connection", bytes.NewReader([]byte("not json")))
	w := httptest.NewRecorder()

	h.TestConnection(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestTestConnection_InvalidDomain(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(TestConnectionRequest{
		ShopURL:     "nonexistent.invalid",
		APIKeyID:    "fakekey",
		APIPassword: "fakepass",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/shops/test-connection", bytes.NewReader(body))
	w := httptest.NewRecorder()

	h.TestConnection(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 (error returned in body), got %d", w.Code)
	}

	var resp TestConnectionResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.OK {
		t.Error("expected ok=false for invalid domain")
	}
	if resp.Error == "" {
		t.Error("expected error message for invalid domain")
	}
}

func TestCheckAccess_NotFound(t *testing.T) {
	h, _ := setupShopHandler()

	req := httptest.NewRequest(http.MethodPost, "/api/shops/nonexistent/check-access", nil)
	req.SetPathValue("id", "nonexistent")
	w := httptest.NewRecorder()

	h.CheckAccess(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestCheckAccess_DecryptFail(t *testing.T) {
	h, repo := setupShopHandler()

	shop, _ := repo.Create("user-1", "Тестовый", "test.ru", "k", "not-a-valid-ciphertext", false, true, false, false)

	req := httptest.NewRequest(http.MethodPost, "/api/shops/"+shop.ID+"/check-access", nil)
	req.SetPathValue("id", shop.ID)
	w := httptest.NewRecorder()

	h.CheckAccess(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 on decrypt fail, got %d", w.Code)
	}
	var resp CheckAccessResponse
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp.Error == "" {
		t.Error("expected error message")
	}
}

func TestShopCreate_NameRequired(t *testing.T) {
	h, _ := setupShopHandler()

	body, _ := json.Marshal(ShopRequest{
		ShopURL:     "test.ru",
		APIKeyID:    "key",
		APIPassword: strPtr("pass"),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()

	h.Create(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing name, got %d", w.Code)
	}
}

func TestShopCreate_Limit(t *testing.T) {
	repo := newMockShopRepo()
	aiKeyRepo := newMockAIKeyRepo()
	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	h := NewShopHandler(repo, aiKeyRepo, aes, nil, &fixedPlanSource{}, 2)

	for i := 0; i < 2; i++ {
		body, _ := json.Marshal(ShopRequest{
			Name: "Shop", ShopURL: "s.myinsales.ru", APIKeyID: "k", APIPassword: strPtr("p"),
		})
		req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
		req = req.WithContext(withUserID(req.Context(), "user-1"))
		w := httptest.NewRecorder()
		h.Create(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("create %d: got %d", i, w.Code)
		}
	}

	body, _ := json.Marshal(ShopRequest{
		Name: "Shop3", ShopURL: "s3.myinsales.ru", APIKeyID: "k", APIPassword: strPtr("p"),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()
	h.Create(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("third create at limit=2: got %d, want 403", w.Code)
	}
}

// SSRF-guard: shop_url уходит в исходящие запросы — допускается только host[:port].
func TestShopCreate_ShopURLValidation(t *testing.T) {
	cases := []struct {
		url  string
		code int
		want string // ожидаемый shop_url в ответе (для 201)
	}{
		{"user@evil.com", http.StatusBadRequest, ""},
		{"myshop.myinsales.ru/steal?x=", http.StatusBadRequest, ""},
		{"host name", http.StatusBadRequest, ""},
		{"https://MyShop.MyInSales.ru/", http.StatusCreated, "myshop.myinsales.ru"},
	}
	for _, tc := range cases {
		h, _ := setupShopHandler()
		body, _ := json.Marshal(ShopRequest{Name: "t", ShopURL: tc.url, APIKeyID: "k", APIPassword: strPtr("p")})
		req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
		req = req.WithContext(withUserID(req.Context(), "user-1"))
		w := httptest.NewRecorder()
		h.Create(w, req)
		if w.Code != tc.code {
			t.Errorf("shop_url %q: expected %d, got %d: %s", tc.url, tc.code, w.Code, w.Body.String())
			continue
		}
		if tc.code == http.StatusCreated {
			var resp ShopResponse
			json.NewDecoder(w.Body).Decode(&resp)
			if resp.ShopURL != tc.want {
				t.Errorf("shop_url %q: expected normalized %q, got %q", tc.url, tc.want, resp.ShopURL)
			}
		}
	}
}

func TestShopCreate_PDNLockForced(t *testing.T) {
	repo := newMockShopRepo()
	aiKeyRepo := newMockAIKeyRepo()
	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	plans := &fixedPlanSource{plan: &storage.Plan{Name: "Старт", PDNLock: true}}
	h := NewShopHandler(repo, aiKeyRepo, aes, nil, plans, 0)

	body, _ := json.Marshal(ShopRequest{Name: "S", ShopURL: "lock.myinsales.ru", APIKeyID: "k", APIPassword: strPtr("p")})
	req := httptest.NewRequest(http.MethodPost, "/api/shops", bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	w := httptest.NewRecorder()
	h.Create(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: got %d: %s", w.Code, w.Body.String())
	}
	var resp ShopResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.PDNEnabled || !resp.PDNLocked {
		t.Fatalf("pdn_lock must force pdn_enabled=true and set pdn_locked, got (%v,%v)", resp.PDNEnabled, resp.PDNLocked)
	}
}

func TestShopUpdate_PDNLockConflict(t *testing.T) {
	repo := newMockShopRepo()
	aiKeyRepo := newMockAIKeyRepo()
	aes, _ := auth.NewAESCipher("12345678901234567890123456789012")
	plans := &fixedPlanSource{plan: &storage.Plan{Name: "Старт", PDNLock: true}}
	h := NewShopHandler(repo, aiKeyRepo, aes, nil, plans, 0)
	shop, _ := repo.Create("user-1", "S", "lock2.myinsales.ru", "k", "enc", false, false, true, false)

	body, _ := json.Marshal(ShopRequest{Name: "S2", ShopURL: shop.ShopURL, APIKeyID: "k", PDNEnabled: false})
	req := httptest.NewRequest(http.MethodPut, "/api/shops/"+shop.ID, bytes.NewReader(body))
	req = req.WithContext(withUserID(req.Context(), "user-1"))
	req.SetPathValue("id", shop.ID)
	w := httptest.NewRecorder()
	h.Update(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("pdn_lock disable attempt: got %d, want 409: %s", w.Code, w.Body.String())
	}
}
