package handlers

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/chubuk/mcp-is/internal/storage"
)

type mockUserRepo struct {
	mu                sync.RWMutex
	users             map[string]*storage.User
	counter           int
	cleanExpiredCalls int
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{users: make(map[string]*storage.User)}
}

func (m *mockUserRepo) Create(nickname, email, phone, firstName, lastName, passwordHash string) (*storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	email = strings.ToLower(strings.TrimSpace(email)) // mirrors storage.normalizeEmail
	for _, u := range m.users {
		if u.Nickname == nickname || (email != "" && u.Email == email) || (phone != "" && u.Phone == phone) {
			return nil, fmt.Errorf("duplicate")
		}
	}

	m.counter++
	u := &storage.User{
		ID:            fmt.Sprintf("user-%d", m.counter),
		Nickname:      nickname,
		Email:         email,
		Phone:         phone,
		FirstName:     firstName,
		LastName:      lastName,
		PasswordHash:  passwordHash,
		EmailVerified: true,
		CreatedAt:     "2026-01-01T00:00:00Z",
	}
	m.users[u.ID] = u
	return u, nil
}

func (m *mockUserRepo) CreateSuperAdmin(nickname, email, phone, firstName, lastName, passwordHash string) (*storage.User, error) {
	u, err := m.Create(nickname, email, phone, firstName, lastName, passwordHash)
	if err != nil {
		return nil, err
	}
	u.Role = "super_admin"
	u.RequirePasswordChange = true
	return u, nil
}

func (m *mockUserRepo) GetByID(id string) (*storage.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockUserRepo) GetByLogin(login string) (*storage.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, u := range m.users {
		if u.Nickname == login || u.Email == login || u.Phone == login {
			return u, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockUserRepo) GetByEmail(email string) (*storage.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, u := range m.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockUserRepo) ListAll() ([]storage.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var users []storage.User
	for _, u := range m.users {
		users = append(users, *u)
	}
	return users, nil
}

func (m *mockUserRepo) ListFiltered(page, perPage int, query string, exemptOnly bool) ([]storage.User, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var filtered []storage.User
	for _, u := range m.users {
		if exemptOnly && !u.BillingExempt {
			continue
		}
		if query == "" ||
			strings.Contains(strings.ToLower(u.Nickname), strings.ToLower(query)) ||
			strings.Contains(strings.ToLower(u.Email), strings.ToLower(query)) ||
			strings.Contains(strings.ToLower(u.Phone), strings.ToLower(query)) ||
			strings.Contains(strings.ToLower(u.FirstName), strings.ToLower(query)) ||
			strings.Contains(strings.ToLower(u.LastName), strings.ToLower(query)) {
			filtered = append(filtered, *u)
		}
	}

	total := len(filtered)
	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}

	return filtered[start:end], total, nil
}

func (m *mockUserRepo) UpdateRole(id, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.Role = role
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockUserRepo) UpdateStatus(id string, isActive bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.IsActive = isActive
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockUserRepo) SetBillingExempt(ctx context.Context, id string, exempt bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.BillingExempt = exempt
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockUserRepo) UpdatePassword(id, passwordHash string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.PasswordHash = passwordHash
		u.TokenVersion++
		return u.TokenVersion, nil
	}
	return 0, fmt.Errorf("not found")
}

func (m *mockUserRepo) UpdateRequirePasswordChange(id string, value bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.RequirePasswordChange = value
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockUserRepo) UpdateEmailVerified(id string, verified bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, ok := m.users[id]; ok {
		u.EmailVerified = verified
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockUserRepo) PurgeUnverified(olderThanSeconds int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var n int64
	for id, u := range m.users {
		if !u.EmailVerified {
			delete(m.users, id)
			n++
		}
	}
	return n, nil
}

func (m *mockUserRepo) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.users, id)
	return nil
}

func (m *mockUserRepo) Count() (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.users), nil
}

func (m *mockUserRepo) CreateResetToken(userID, token string, expiresAt string) error {
	return nil
}

func (m *mockUserRepo) GetByResetToken(token string) (*storage.User, error) {
	return nil, fmt.Errorf("not found")
}

func (m *mockUserRepo) ClearResetTokens(userID string) error {
	return nil
}

func (m *mockUserRepo) CleanExpiredResetTokens() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanExpiredCalls++
	return nil
}

// fixedPlanSource — фейк тарифа для хендлер-тестов (ПДн-замок, лимит ключей).
type fixedPlanSource struct {
	plan *storage.Plan
}

func (f *fixedPlanSource) PlanForShop(ctx context.Context, shopID string) (*storage.Plan, error) {
	if f.plan == nil {
		return &storage.Plan{Name: "Старт"}, nil
	}
	return f.plan, nil
}

func (f *fixedPlanSource) PDNLockByUser(ctx context.Context, userID string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

type mockShopRepo struct {
	mu      sync.RWMutex
	shops   map[string]*storage.Shop
	counter int
}

func newMockShopRepo() *mockShopRepo {
	return &mockShopRepo{shops: make(map[string]*storage.Shop)}
}

func (m *mockShopRepo) Create(userID, name, shopURL, apiKeyID, apiPasswordEncrypted string, isDefault, isReadOnly, pdnEnabled, isDeleteDenied bool) (*storage.Shop, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.counter++
	s := &storage.Shop{
		ID:                   fmt.Sprintf("shop-%d", m.counter),
		UserID:               userID,
		Name:                 name,
		ShopURL:              shopURL,
		APIKeyID:             apiKeyID,
		APIPasswordEncrypted: apiPasswordEncrypted,
		IsDefault:            isDefault,
		IsReadOnly:           isReadOnly,
		IsDeleteDenied:       isDeleteDenied,
		PDNEnabled:           pdnEnabled,
		CreatedAt:            "2026-01-01T00:00:00Z",
	}
	m.shops[s.ID] = s
	return s, nil
}

func (m *mockShopRepo) GetByID(id string) (*storage.Shop, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if s, ok := m.shops[id]; ok {
		return s, nil
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockShopRepo) ListByUserID(userID string) ([]storage.Shop, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []storage.Shop
	for _, s := range m.shops {
		if s.UserID == userID {
			result = append(result, *s)
		}
	}
	return result, nil
}

func (m *mockShopRepo) ListByUserIDFiltered(userID string, page, perPage int) ([]storage.Shop, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var filtered []storage.Shop
	for _, s := range m.shops {
		if s.UserID == userID {
			filtered = append(filtered, *s)
		}
	}

	total := len(filtered)
	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}

	return filtered[start:end], total, nil
}

func (m *mockShopRepo) GetDefault(userID string) (*storage.Shop, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, s := range m.shops {
		if s.UserID == userID && s.IsDefault {
			return s, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockShopRepo) Update(id, name, shopURL, apiKeyID, apiPasswordEncrypted string, isDefault, isReadOnly, pdnEnabled, isDeleteDenied bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.shops[id]; ok {
		s.Name = name
		s.ShopURL = shopURL
		s.APIKeyID = apiKeyID
		s.APIPasswordEncrypted = apiPasswordEncrypted
		s.IsDefault = isDefault
		s.IsReadOnly = isReadOnly
		s.IsDeleteDenied = isDeleteDenied
		s.PDNEnabled = pdnEnabled
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) UpdateAPIPassword(id, apiPasswordEncrypted string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.shops[id]; ok {
		s.APIPasswordEncrypted = apiPasswordEncrypted
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) UpdateBillingStatus(id, status string, until *time.Time, payURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.shops[id]; ok {
		s.BillingStatus = status
		s.BillingUntil = until
		s.BillingPayURL = payURL
		now := time.Now()
		s.BillingCheckedAt = &now
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) UpdateChargeMonthly(id string, monthly int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.shops[id]; ok {
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) UpdateCapabilities(id, capabilitiesJSON string, checkedAt *time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.shops[id]; ok {
		s.Capabilities = capabilitiesJSON
		s.CapabilitiesCheckedAt = checkedAt
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) ResetBillingState(ctx context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.shops {
		if s.UserID == userID {
			s.BillingStatus = "active"
		}
	}
	return nil
}

func (m *mockShopRepo) UpdateSettingsSnapshot(id, settingsJSON string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.shops[id]; ok {
		s.SettingsSnapshot = settingsJSON
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockShopRepo) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.shops, id)
	return nil
}

type mockAIKeyRepo struct {
	mu      sync.RWMutex
	keys    map[string]*storage.AIKey
	counter int
}

func newMockAIKeyRepo() *mockAIKeyRepo {
	return &mockAIKeyRepo{keys: make(map[string]*storage.AIKey)}
}

func (m *mockAIKeyRepo) Create(userID, keyHash, name string) (*storage.AIKey, error) {
	return m.CreateForShop(userID, "", keyHash, name)
}

func (m *mockAIKeyRepo) CountByShop(ctx context.Context, shopID string) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, k := range m.keys {
		if k.ShopID == shopID {
			n++
		}
	}
	return n, nil
}

func (m *mockAIKeyRepo) CreateForShop(userID, shopID, keyHash, name string) (*storage.AIKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.counter++
	k := &storage.AIKey{
		ID:        fmt.Sprintf("key-%d", m.counter),
		UserID:    userID,
		ShopID:    shopID,
		KeyHash:   keyHash,
		Name:      name,
		CreatedAt: "2026-01-01T00:00:00Z",
	}
	m.keys[k.ID] = k
	return k, nil
}

func (m *mockAIKeyRepo) GetByHash(keyHash string) (*storage.AIKey, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, k := range m.keys {
		if k.KeyHash == keyHash {
			return k, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) ListByUserID(userID string) ([]storage.AIKey, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []storage.AIKey
	for _, k := range m.keys {
		if k.UserID == userID {
			result = append(result, *k)
		}
	}
	return result, nil
}

func (m *mockAIKeyRepo) ListByUserIDFiltered(userID string, page, perPage int) ([]storage.AIKey, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var filtered []storage.AIKey
	for _, k := range m.keys {
		if k.UserID == userID {
			filtered = append(filtered, *k)
		}
	}

	total := len(filtered)
	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}

	return filtered[start:end], total, nil
}

func (m *mockAIKeyRepo) UpdateLastUsed(id string) error {
	return nil
}

func (m *mockAIKeyRepo) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.keys, id)
	return nil
}

func (m *mockAIKeyRepo) GetByID(id string) (*storage.AIKey, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if k, ok := m.keys[id]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdateCommandPolicy(id, policyJSON string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.CommandPolicy = policyJSON
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdatePDNEnabled(id string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.PDNEnabled = enabled
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdateName(id, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.Name = name
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdateKeyHash(id, keyHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.KeyHash = keyHash
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdateConnectionName(id, connectionName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.ConnectionName = connectionName
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAIKeyRepo) UpdateShopBinding(id, shopID, connectionName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if k, ok := m.keys[id]; ok {
		k.ShopID = shopID
		k.ConnectionName = connectionName
		return nil
	}
	return fmt.Errorf("not found")
}

type mockAppInstallRepo struct {
	mu       sync.RWMutex
	installs map[string]*storage.AppInstall
}

func newMockAppInstallRepo() *mockAppInstallRepo {
	return &mockAppInstallRepo{installs: make(map[string]*storage.AppInstall)}
}

func (m *mockAppInstallRepo) UpsertInstall(insalesID, shopHost, apiPasswordEncrypted string) (*storage.AppInstall, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.installs[insalesID]
	if !ok {
		a = &storage.AppInstall{ID: "inst-" + insalesID, InsalesID: insalesID}
		m.installs[insalesID] = a
	}
	a.ShopHost = shopHost
	a.APIPasswordEncrypted = apiPasswordEncrypted
	a.Status = "installed"
	a.UninstalledAt = ""
	return a, nil
}

func (m *mockAppInstallRepo) GetByInsalesID(insalesID string) (*storage.AppInstall, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if a, ok := m.installs[insalesID]; ok {
		cp := *a
		return &cp, nil
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) GetByShopID(shopID string) (*storage.AppInstall, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, a := range m.installs {
		if a.ShopID == shopID && a.Status == "installed" {
			cp := *a
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) MarkUninstalled(insalesID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.installs[insalesID]; ok {
		a.Status = "uninstalled"
		a.ShopID = ""
		a.UninstalledAt = "2026-01-01T00:00:00Z"
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) SetPendingLink(insalesID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.installs[insalesID]; ok {
		a.Status = "pending_link"
		if a.UserID == "" { // mirrors SQL COALESCE(NULLIF(user_id,''), $2)
			a.UserID = userID
		}
		a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		return nil
	}
	return fmt.Errorf("not found")
}

// PurgeStalePendingLink mirrors the SQL: reset abandoned pending_link rows to
// the unbound installed state, clearing user_id (anti-takeover).
func (m *mockAppInstallRepo) PurgeStalePendingLink(olderThanSeconds int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().UTC().Add(-time.Duration(olderThanSeconds) * time.Second)
	var n int64
	for _, a := range m.installs {
		if a.Status != "pending_link" {
			continue
		}
		updated, err := time.Parse(time.RFC3339, a.UpdatedAt)
		if err != nil || updated.Before(cutoff) {
			a.Status = "installed"
			a.UserID = ""
			n++
		}
	}
	return n, nil
}

func (m *mockAppInstallRepo) LinkShop(insalesID, userID, shopID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.installs[insalesID]; ok {
		a.Status = "installed"
		a.UserID = userID
		a.ShopID = shopID
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) SetUser(insalesID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.installs[insalesID]; ok {
		a.UserID = userID
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) TouchAutologin(insalesID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.installs[insalesID]; ok {
		a.UpdatedAt = time.Now().UTC().Format(time.RFC3339) // мок: отдельной last_autologin нет в структуре
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *mockAppInstallRepo) GetInstalledShopHostByUser(ctx context.Context, userID string, impersonated bool) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var best *storage.AppInstall
	for _, a := range m.installs {
		if a.UserID == userID && a.Status == "installed" {
			if best == nil || a.UpdatedAt > best.UpdatedAt {
				best = a
			}
		}
	}
	if best == nil {
		return "", nil
	}
	return best.ShopHost, nil
}
