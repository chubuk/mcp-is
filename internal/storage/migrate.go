package storage

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

func RunMigrations(pool *pgxpool.Pool) {
	migrations := []string{
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS is_read_only BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS jurisdiction TEXT DEFAULT 'AUTO'`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS pdn_enabled BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_status TEXT NOT NULL DEFAULT 'active'`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_until TIMESTAMPTZ`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_checked_at TIMESTAMPTZ`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_pay_url TEXT DEFAULT ''`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS capabilities TEXT DEFAULT ''`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS capabilities_checked_at TIMESTAMPTZ`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS settings_snapshot TEXT DEFAULT ''`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS is_delete_denied BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS command_policy TEXT DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS idx_app_installs_shop ON app_installs(shop_id)`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS require_password_change BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT TRUE`,
		`ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS pdn_enabled BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS shop_id UUID REFERENCES shops(id) ON DELETE SET NULL`,
		`ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS connection_name TEXT`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_keys_user_connection ON ai_keys(user_id, connection_name) WHERE connection_name IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS app_installs (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			insales_id TEXT UNIQUE NOT NULL,
			shop_host TEXT NOT NULL,
			api_password_encrypted TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'installed',
			user_id UUID REFERENCES users(id) ON DELETE SET NULL,
			shop_id UUID REFERENCES shops(id) ON DELETE SET NULL,
			installed_at TIMESTAMPTZ DEFAULT NOW(),
			uninstalled_at TIMESTAMPTZ,
			updated_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_app_installs_user ON app_installs(user_id)`,
		`ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS last_autologin_at TIMESTAMPTZ`,
		`CREATE INDEX IF NOT EXISTS idx_app_installs_status ON app_installs(status)`,
		`CREATE TABLE IF NOT EXISTS email_templates (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			key TEXT UNIQUE NOT NULL,
			name TEXT NOT NULL,
			subject TEXT NOT NULL,
			html_body TEXT NOT NULL,
			text_body TEXT DEFAULT '',
			description TEXT DEFAULT '',
			required_vars TEXT[] DEFAULT '{}',
			is_modified BOOLEAN DEFAULT FALSE,
			updated_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS audit_log (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			request_id TEXT,
			user_id TEXT,
			api_key_id TEXT,
			shop_id TEXT,
			tool_name TEXT NOT NULL,
			action TEXT NOT NULL,
			args_hash TEXT,
			result_ok BOOLEAN
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_log_created ON audit_log(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_log_tool ON audit_log(tool_name)`,
		`CREATE TABLE IF NOT EXISTS idempotency_keys (
			ai_key_id TEXT NOT NULL,
			key TEXT NOT NULL,
			tool TEXT NOT NULL,
			request_hash TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			response JSONB,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (ai_key_id, key)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_idempotency_keys_created ON idempotency_keys(created_at)`,
		`CREATE TABLE IF NOT EXISTS mcp_client_types (
			id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
			name TEXT NOT NULL UNIQUE,
			config_key TEXT NOT NULL,
			config_format TEXT NOT NULL DEFAULT 'json',
			config_template TEXT NOT NULL,
			file_name TEXT NOT NULL DEFAULT '',
			file_description TEXT NOT NULL DEFAULT '',
			sort_order INTEGER DEFAULT 0,
			is_active BOOLEAN DEFAULT true,
			created_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS plans (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name TEXT UNIQUE NOT NULL,
			price INTEGER NOT NULL,
			monthly_limit INTEGER NOT NULL,
			allowed_tools TEXT DEFAULT '',
			is_default BOOLEAN DEFAULT FALSE,
			sort_order INTEGER DEFAULT 0,
			created_at TIMESTAMPTZ DEFAULT NOW(),
			updated_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS plan_id UUID REFERENCES plans(id)`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS next_plan_id UUID REFERENCES plans(id)`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_until TIMESTAMPTZ`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT ''`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_monthly INTEGER`,
		`ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE`,
		`ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT ''`,
		`ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS usage_counters (
			insales_id TEXT NOT NULL,
			month TEXT NOT NULL,
			calls BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (insales_id, month)
		)`,
		// v1.1.0 — настройка функционала тарифов (лимит ИИ-ключей, ПДн-замок)
		`ALTER TABLE plans ADD COLUMN IF NOT EXISTS max_ai_keys INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE plans ADD COLUMN IF NOT EXISTS pdn_lock BOOLEAN NOT NULL DEFAULT FALSE`,
		// Бэкфилл сида: якорь is_default и пустой allowed_tools — админские правки не перезаписываем.
		`UPDATE plans SET max_ai_keys = 3, pdn_lock = TRUE,
			allowed_tools = 'class:read,group:catalog:write,group:orders:write,group:clients:write',
			updated_at = NOW()
		 WHERE is_default AND allowed_tools = ''`,
		// v1.1.0 — компед-пользователи (отмена проверки оплаты тарифа админом)
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS billing_exempt BOOLEAN NOT NULL DEFAULT FALSE`,
		// v1.1.1 — security audit: token_version = отзыв всех JWT при смене пароля;
		// reset-токены хранятся только как SHA-256 хеш (plaintext-токены инвалидируются).
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE password_resets ADD COLUMN IF NOT EXISTS token_hash TEXT`,
		`DELETE FROM password_resets WHERE token_hash IS NULL`,
		`ALTER TABLE password_resets DROP COLUMN IF EXISTS token`,
		`DROP INDEX IF EXISTS idx_password_resets_token`,
		`CREATE INDEX IF NOT EXISTS idx_password_resets_token_hash ON password_resets(token_hash)`,
	}

	for i, migration := range migrations {
		_, err := pool.Exec(context.Background(), migration)
		if err != nil {
			slog.Error("migration failed", "index", i+1, "error", err)
		} else {
			slog.Debug("migration applied", "index", i+1)
		}
	}

	// Also run from migrations.sql file if exists
	if data, err := os.ReadFile("internal/storage/migrations.sql"); err == nil {
		_, err := pool.Exec(context.Background(), string(data))
		if err != nil {
			slog.Debug("migrations.sql already applied or error", "error", err)
		}
	}

	// Fail-fast: колонки планов читает authSelectSQL на каждом MCP-вызове. Миграции
	// non-fatal, но упавший ALTER означал бы 401 на все ключи с одной строкой в логе —
	// сервер обязан не стартовать.
	var maxKeys int
	var anyLock bool
	if err := pool.QueryRow(context.Background(),
		`SELECT COALESCE(MAX(max_ai_keys),0), COALESCE(BOOL_OR(pdn_lock),false) FROM plans`,
	).Scan(&maxKeys, &anyLock); err != nil {
		slog.Error("plans columns missing after migrations — aborting startup", "error", err)
		os.Exit(1)
	}

	slog.Info("database migrations completed")
}
