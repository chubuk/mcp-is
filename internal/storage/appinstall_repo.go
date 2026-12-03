package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AppInstall struct {
	ID                   string
	InsalesID            string
	ShopHost             string
	APIPasswordEncrypted string
	Status               string // installed | uninstalled | pending_link
	UserID               string
	ShopID               string
	InstalledAt          string
	UninstalledAt        string
	UpdatedAt            string
	TrialUsed            bool   // триал использован (якорь one-trial-per-insales_id)
	OverageUsed          string // 'YYYY-MM' последнего использования переполосы (зеркало shops)
	CleanMonths          int    // зеркала состояния переполосы, переживают uninstall
}

type AppInstallRepository struct {
	db *pgxpool.Pool
}

func NewAppInstallRepository(db *pgxpool.Pool) *AppInstallRepository {
	return &AppInstallRepository{db: db}
}

const appInstallCols = `id, insales_id, shop_host, api_password_encrypted, status,
	COALESCE(user_id::text,''), COALESCE(shop_id::text,''), installed_at::text,
	COALESCE(uninstalled_at::text,''), updated_at::text,
	COALESCE(trial_used,false), COALESCE(overage_used,''), COALESCE(clean_months,0)`

// UpsertInstall stores the per-shop app password from an install (or reinstall) callback.
func (r *AppInstallRepository) UpsertInstall(insalesID, shopHost, apiPasswordEncrypted string) (*AppInstall, error) {
	var a AppInstall
	err := r.db.QueryRow(context.Background(),
		`INSERT INTO app_installs (insales_id, shop_host, api_password_encrypted, status)
		 VALUES ($1, $2, $3, 'installed')
		 ON CONFLICT (insales_id) DO UPDATE SET
		   shop_host = EXCLUDED.shop_host,
		   api_password_encrypted = EXCLUDED.api_password_encrypted,
		   status = 'installed',
		   uninstalled_at = NULL,
		   updated_at = NOW()
		 RETURNING `+appInstallCols,
		insalesID, shopHost, apiPasswordEncrypted,
	).Scan(&a.ID, &a.InsalesID, &a.ShopHost, &a.APIPasswordEncrypted, &a.Status,
		&a.UserID, &a.ShopID, &a.InstalledAt, &a.UninstalledAt, &a.UpdatedAt,
		&a.TrialUsed, &a.OverageUsed, &a.CleanMonths)
	if err != nil {
		return nil, fmt.Errorf("upsert app install: %w", err)
	}
	return &a, nil
}

func (r *AppInstallRepository) GetByInsalesID(insalesID string) (*AppInstall, error) {
	var a AppInstall
	err := r.db.QueryRow(context.Background(),
		`SELECT `+appInstallCols+` FROM app_installs WHERE insales_id = $1`, insalesID,
	).Scan(&a.ID, &a.InsalesID, &a.ShopHost, &a.APIPasswordEncrypted, &a.Status,
		&a.UserID, &a.ShopID, &a.InstalledAt, &a.UninstalledAt, &a.UpdatedAt,
		&a.TrialUsed, &a.OverageUsed, &a.CleanMonths)
	if err != nil {
		return nil, fmt.Errorf("app install not found: %w", err)
	}
	return &a, nil
}

// GetByShopID returns the installed app for the shop (billing credentials source).
func (r *AppInstallRepository) GetByShopID(shopID string) (*AppInstall, error) {
	var a AppInstall
	err := r.db.QueryRow(context.Background(),
		`SELECT `+appInstallCols+` FROM app_installs WHERE shop_id = $1 AND status = 'installed'`, shopID,
	).Scan(&a.ID, &a.InsalesID, &a.ShopHost, &a.APIPasswordEncrypted, &a.Status,
		&a.UserID, &a.ShopID, &a.InstalledAt, &a.UninstalledAt, &a.UpdatedAt,
		&a.TrialUsed, &a.OverageUsed, &a.CleanMonths)
	if err != nil {
		return nil, fmt.Errorf("app install not found for shop: %w", err)
	}
	return &a, nil
}

// MarkUninstalled flags the install and clears the shop link (shop row deleted by caller).
func (r *AppInstallRepository) MarkUninstalled(insalesID string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET status = 'uninstalled', uninstalled_at = NOW(), shop_id = NULL, updated_at = NOW()
		 WHERE insales_id = $1`, insalesID)
	if err != nil {
		return fmt.Errorf("mark uninstalled: %w", err)
	}
	return nil
}

// SetPendingLink records that autologin matched an existing user — link completes after login.
func (r *AppInstallRepository) SetPendingLink(insalesID, userID string) error {
	// Never rewrite ownership: an install already bound to a user keeps its binding.
	_, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET status = 'pending_link', user_id = COALESCE(user_id, $2::uuid), updated_at = NOW()
		 WHERE insales_id = $1`, insalesID, userID)
	if err != nil {
		return fmt.Errorf("set pending link: %w", err)
	}
	return nil
}

// LinkShop binds the install to a provisioned user + shop.
func (r *AppInstallRepository) LinkShop(insalesID, userID, shopID string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET status = 'installed', user_id = $2, shop_id = $3, updated_at = NOW()
		 WHERE insales_id = $1`, insalesID, userID, shopID)
	if err != nil {
		return fmt.Errorf("link shop: %w", err)
	}
	return nil
}

// PurgeStalePendingLink resets abandoned pending_link rows to the unbound
// installed state. user_id MUST be cleared too: SetPendingLink writes it, and a
// leftover binding would send autologin down the returning-user branch and issue
// a session without login (anti-takeover hole).
func (r *AppInstallRepository) PurgeStalePendingLink(olderThanSeconds int64) (int64, error) {
	tag, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET status = 'installed', user_id = NULL, updated_at = NOW()
		 WHERE status = 'pending_link' AND updated_at < NOW() - make_interval(secs => $1)`,
		olderThanSeconds)
	if err != nil {
		return 0, fmt.Errorf("purge stale pending links: %w", err)
	}
	return tag.RowsAffected(), nil
}

// SetUser sets the owning user without touching shop binding.
func (r *AppInstallRepository) SetUser(insalesID, userID string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET user_id = $2, updated_at = NOW() WHERE insales_id = $1`, insalesID, userID)
	if err != nil {
		return fmt.Errorf("set user: %w", err)
	}
	return nil
}

// TouchAutologin stamps the last autologin entry from this shop. Deliberately
// does NOT touch updated_at: /api/me impersonation sorts by updated_at ("last
// linked shop"), while normal login sorts by last_autologin_at ("shop the user
// came from").
func (r *AppInstallRepository) TouchAutologin(insalesID string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE app_installs SET last_autologin_at = NOW() WHERE insales_id = $1`, insalesID)
	if err != nil {
		return fmt.Errorf("touch autologin: %w", err)
	}
	return nil
}

// GetInstalledShopHostByUser returns the shop host for the footer backlink.
// impersonated: last linked shop (updated_at); otherwise: last autologin shop.
func (r *AppInstallRepository) GetInstalledShopHostByUser(ctx context.Context, userID string, impersonated bool) (string, error) {
	order := `ORDER BY last_autologin_at DESC NULLS LAST, updated_at DESC NULLS LAST`
	if impersonated {
		order = `ORDER BY updated_at DESC`
	}
	var host string
	err := r.db.QueryRow(ctx,
		`SELECT shop_host FROM app_installs
		 WHERE user_id = $1::uuid AND status = 'installed' `+order+` LIMIT 1`, userID,
	).Scan(&host)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("get installed shop host: %w", err)
	}
	return host, nil
}
