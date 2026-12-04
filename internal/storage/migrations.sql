-- MCP IS - Database Migrations
-- Этот файл выполняется при каждом обновлении deb-пакета.
-- Используйте ADD COLUMN IF NOT EXISTS для безопасного повторного выполнения.

-- Миграция v0.1.0 (начальная версия)
-- (schema.sql уже содержит базовую схему)

-- Миграция v0.2.0 - Per-shop read-only
ALTER TABLE shops ADD COLUMN IF NOT EXISTS is_read_only BOOLEAN DEFAULT FALSE;

-- Миграция v0.2.1 - Jurisdiction for shops
ALTER TABLE shops ADD COLUMN IF NOT EXISTS jurisdiction TEXT DEFAULT 'AUTO';

-- Миграция v0.2.2 - PDN enabled for shops
ALTER TABLE shops ADD COLUMN IF NOT EXISTS pdn_enabled BOOLEAN DEFAULT FALSE;

-- Миграция v0.8.0 - Billing gate (login free, MCP data gated by payment)
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_status TEXT NOT NULL DEFAULT 'active';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_until TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_checked_at TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_pay_url TEXT DEFAULT '';

-- Миграция v0.10.0 - capabilities probe (снимок прав ключа магазина)
ALTER TABLE shops ADD COLUMN IF NOT EXISTS capabilities TEXT DEFAULT '';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS capabilities_checked_at TIMESTAMPTZ;

-- Миграция v0.12.0 - снимок «Настройки товаров» (дифф доп. полей при проверке)
ALTER TABLE shops ADD COLUMN IF NOT EXISTS settings_snapshot TEXT DEFAULT '';

-- Миграция v0.12.0 - запрет удаления (ClassDelete тулы скрыты для магазина)
ALTER TABLE shops ADD COLUMN IF NOT EXISTS is_delete_denied BOOLEAN DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_app_installs_shop ON app_installs(shop_id);

-- Миграция v0.3.0 (будущее)
-- ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url TEXT;

-- Миграция v0.4.0 - Require password change flag
ALTER TABLE users ADD COLUMN IF NOT EXISTS require_password_change BOOLEAN DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT TRUE;

-- Миграция v0.5.0 - PDN enabled flag for AI keys
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS pdn_enabled BOOLEAN DEFAULT FALSE;

-- Миграция v0.6.0 - Backup tables
CREATE TABLE IF NOT EXISTS backup_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ts TIMESTAMPTZ DEFAULT NOW(),
    status TEXT NOT NULL,
    size_bytes BIGINT DEFAULT 0,
    error_msg TEXT DEFAULT '',
    load_1m NUMERIC(4,2),
    load_5m NUMERIC(4,2),
    load_15m NUMERIC(4,2),
    iowait_pct NUMERIC(5,2),
    duration_ms INTEGER DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_backup_log_ts ON backup_log(ts DESC);

CREATE TABLE IF NOT EXISTS backup_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ts TIMESTAMPTZ DEFAULT NOW(),
    type TEXT NOT NULL,
    message TEXT NOT NULL,
    severity TEXT NOT NULL,
    resolved BOOLEAN DEFAULT false
);

CREATE INDEX IF NOT EXISTS idx_backup_incidents_ts ON backup_incidents(ts DESC);
CREATE INDEX IF NOT EXISTS idx_backup_incidents_severity ON backup_incidents(severity);

-- Миграция v0.7.0 - MCP client types
CREATE TABLE IF NOT EXISTS mcp_client_types (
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
);

-- Миграция v0.8.0 - InSales app installs (external application mode)
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS shop_id UUID REFERENCES shops(id) ON DELETE SET NULL;

-- Миграция - AI key connection_name (алиас соединения; NULL = легаси, без backfill)
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS connection_name TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_keys_user_connection ON ai_keys(user_id, connection_name) WHERE connection_name IS NOT NULL;

-- Миграция v0.10.0 - политика ИИ-ключа (JSON: default/groups/commands)
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS command_policy TEXT DEFAULT '';

CREATE TABLE IF NOT EXISTS app_installs (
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
);

CREATE INDEX IF NOT EXISTS idx_app_installs_user ON app_installs(user_id);
CREATE INDEX IF NOT EXISTS idx_app_installs_status ON app_installs(status);

-- Миграция - магазин последнего autologin-входа (NULL = не входил; NOT touched by other updates)
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS last_autologin_at TIMESTAMPTZ;

-- Миграция v0.9.0 - Email templates (runtime edit)
CREATE TABLE IF NOT EXISTS email_templates (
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
);

-- Audit log for MCP write-tool calls (args as hash only)
CREATE TABLE IF NOT EXISTS audit_log (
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
);
CREATE INDEX IF NOT EXISTS idx_audit_log_created ON audit_log(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_log_tool ON audit_log(tool_name);

-- Миграция v0.11.0 - Idempotency keys для create-операций MCP
CREATE TABLE IF NOT EXISTS idempotency_keys (
    ai_key_id TEXT NOT NULL,
    key TEXT NOT NULL,
    tool TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    response JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (ai_key_id, key)
);
CREATE INDEX IF NOT EXISTS idx_idempotency_keys_created ON idempotency_keys(created_at);

-- Миграция v0.13.0 - Тарифы и оплата (plans, счётчики вызовов, триал)
CREATE TABLE IF NOT EXISTS plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    price INTEGER NOT NULL,
    monthly_limit INTEGER NOT NULL,
    allowed_tools TEXT DEFAULT '',
    is_default BOOLEAN DEFAULT FALSE,
    sort_order INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

ALTER TABLE shops ADD COLUMN IF NOT EXISTS plan_id UUID REFERENCES plans(id);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS next_plan_id UUID REFERENCES plans(id);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_until TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT '';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_monthly INTEGER;

ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE;
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT '';
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS usage_counters (
    insales_id TEXT NOT NULL,
    month TEXT NOT NULL,
    calls BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (insales_id, month)
);

-- Миграция v1.1.0 - Настройка функционала тарифов (лимит ИИ-ключей, ПДн-замок)
ALTER TABLE plans ADD COLUMN IF NOT EXISTS max_ai_keys INTEGER NOT NULL DEFAULT 0;
ALTER TABLE plans ADD COLUMN IF NOT EXISTS pdn_lock BOOLEAN NOT NULL DEFAULT FALSE;

-- Бэкфилл сида: якорь is_default и пустой allowed_tools — админские правки не перезаписываем.
UPDATE plans SET max_ai_keys = 3, pdn_lock = TRUE,
    allowed_tools = 'class:read,group:catalog:write,group:orders:write,group:clients:write',
    updated_at = NOW()
WHERE is_default AND allowed_tools = '';

-- Миграция v1.1.0 - Компед-пользователи (отмена проверки оплаты тарифа админом)
ALTER TABLE users ADD COLUMN IF NOT EXISTS billing_exempt BOOLEAN NOT NULL DEFAULT FALSE;
