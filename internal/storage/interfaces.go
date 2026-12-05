package storage

import (
	"context"
	"time"
)

type UserRepositoryInterface interface {
	Create(nickname, email, phone, firstName, lastName, passwordHash string) (*User, error)
	CreateSuperAdmin(nickname, email, phone, firstName, lastName, passwordHash string) (*User, error)
	GetByID(id string) (*User, error)
	GetByLogin(login string) (*User, error)
	GetByEmail(email string) (*User, error)
	ListAll() ([]User, error)
	ListFiltered(page, perPage int, query string, exemptOnly bool) ([]User, int, error)
	UpdateRole(id, role string) error
	UpdateStatus(id string, isActive bool) error
	SetBillingExempt(ctx context.Context, id string, exempt bool) error
	UpdatePassword(id, passwordHash string) (int, error)
	UpdateRequirePasswordChange(id string, value bool) error
	UpdateEmailVerified(id string, verified bool) error
	PurgeUnverified(olderThanSeconds int64) (int64, error)
	Delete(id string) error
	Count() (int, error)
	CreateResetToken(userID, token string, expiresAt string) error
	GetByResetToken(token string) (*User, error)
	ClearResetTokens(userID string) error
	CleanExpiredResetTokens() error
}

type ShopRepositoryInterface interface {
	Create(userID, name, shopURL, apiKeyID, apiPasswordEncrypted string, isDefault, isReadOnly, pdnEnabled, isDeleteDenied bool) (*Shop, error)
	GetByID(id string) (*Shop, error)
	ListByUserID(userID string) ([]Shop, error)
	ListByUserIDFiltered(userID string, page, perPage int) ([]Shop, int, error)
	GetDefault(userID string) (*Shop, error)
	Update(id, name, shopURL, apiKeyID, apiPasswordEncrypted string, isDefault, isReadOnly, pdnEnabled, isDeleteDenied bool) error
	UpdateAPIPassword(id, apiPasswordEncrypted string) error
	UpdateBillingStatus(id, status string, until *time.Time, payURL string) error
	UpdateChargeMonthly(id string, monthly int) error
	UpdateCapabilities(id, capabilitiesJSON string, checkedAt *time.Time) error
	UpdateSettingsSnapshot(id, settingsJSON string) error
	ResetBillingState(ctx context.Context, userID string) error
	Delete(id string) error
}

type AIKeyRepositoryInterface interface {
	Create(userID, keyHash, name string) (*AIKey, error)
	CreateForShop(userID, shopID, keyHash, name string) (*AIKey, error)
	CountByShop(ctx context.Context, shopID string) (int, error)
	GetByHash(keyHash string) (*AIKey, error)
	GetByID(id string) (*AIKey, error)
	ListByUserID(userID string) ([]AIKey, error)
	ListByUserIDFiltered(userID string, page, perPage int) ([]AIKey, int, error)
	UpdateLastUsed(id string) error
	UpdateCommandPolicy(id, policyJSON string) error
	UpdatePDNEnabled(id string, enabled bool) error
	UpdateName(id, name string) error
	UpdateKeyHash(id, keyHash string) error
	UpdateConnectionName(id, connectionName string) error
	UpdateShopBinding(id, shopID, connectionName string) error
	Delete(id string) error
}

type AppInstallRepositoryInterface interface {
	UpsertInstall(insalesID, shopHost, apiPasswordEncrypted string) (*AppInstall, error)
	GetByInsalesID(insalesID string) (*AppInstall, error)
	GetByShopID(shopID string) (*AppInstall, error)
	MarkUninstalled(insalesID string) error
	SetPendingLink(insalesID, userID string) error
	PurgeStalePendingLink(olderThanSeconds int64) (int64, error)
	LinkShop(insalesID, userID, shopID string) error
	SetUser(insalesID, userID string) error
	TouchAutologin(insalesID string) error
	GetInstalledShopHostByUser(ctx context.Context, userID string, impersonated bool) (string, error)
}
