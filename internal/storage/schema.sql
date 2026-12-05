CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Users
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nickname TEXT UNIQUE NOT NULL,
    email TEXT UNIQUE,
    phone TEXT UNIQUE,
    first_name TEXT,
    last_name TEXT,
    password_hash TEXT NOT NULL,
    role TEXT DEFAULT 'user' CHECK (role IN ('user', 'admin', 'super_admin')),
    is_active BOOLEAN DEFAULT TRUE,
    token_version INTEGER NOT NULL DEFAULT 0,
    require_password_change BOOLEAN DEFAULT FALSE,
    email_verified BOOLEAN NOT NULL DEFAULT TRUE,
    billing_exempt BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_users_email ON users(email) WHERE email IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_phone ON users(phone) WHERE phone IS NOT NULL;

-- Shops (InSales credentials)
CREATE TABLE IF NOT EXISTS shops (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    name TEXT DEFAULT '',
    shop_url TEXT NOT NULL,
    api_key_id TEXT NOT NULL,
    api_password_encrypted TEXT NOT NULL,
    is_default BOOLEAN DEFAULT FALSE,
    is_read_only BOOLEAN DEFAULT FALSE,
    is_delete_denied BOOLEAN DEFAULT FALSE,
    jurisdiction TEXT DEFAULT 'AUTO',
    pdn_enabled BOOLEAN DEFAULT FALSE,
    billing_status TEXT NOT NULL DEFAULT 'active', -- active | unpaid | unknown
    billing_until TIMESTAMPTZ,
    billing_checked_at TIMESTAMPTZ,
    billing_pay_url TEXT DEFAULT '',
    capabilities TEXT DEFAULT '',
    capabilities_checked_at TIMESTAMPTZ,
    settings_snapshot TEXT DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shops_user_id ON shops(user_id);

-- AI Keys (for MCP clients)
CREATE TABLE IF NOT EXISTS ai_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    key_hash TEXT UNIQUE NOT NULL,
    name TEXT,
    available_commands TEXT DEFAULT '',
    command_policy TEXT DEFAULT '',
    commands_updated_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_keys_hash ON ai_keys(key_hash);
CREATE INDEX IF NOT EXISTS idx_ai_keys_user_id ON ai_keys(user_id);

-- Password reset tokens (хранится только SHA-256 хеш, plaintext уходит в письмо)
CREATE TABLE IF NOT EXISTS password_resets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_password_resets_token_hash ON password_resets(token_hash);
CREATE INDEX IF NOT EXISTS idx_password_resets_user_id ON password_resets(user_id);

-- Server settings (domain, HTTPS, cert info)
CREATE TABLE IF NOT EXISTS server_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- PDN access log (152-ФЗ compliance)
CREATE TABLE IF NOT EXISTS pdn_access_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ts TIMESTAMPTZ DEFAULT NOW(),
    user_id UUID,
    shop_id UUID,
    tool TEXT,
    data_types TEXT[],
    jurisdiction TEXT,
    llm_provider TEXT,
    masked BOOLEAN
);

CREATE INDEX IF NOT EXISTS idx_pdn_user_id ON pdn_access_log(user_id);
CREATE INDEX IF NOT EXISTS idx_pdn_shop_id ON pdn_access_log(shop_id);
CREATE INDEX IF NOT EXISTS idx_pdn_ts ON pdn_access_log(ts);

-- AI keys bound to a specific shop (app installs). NULL = user's default shop (personal mode).
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS shop_id UUID REFERENCES shops(id) ON DELETE SET NULL;

-- Connection alias shown in client configs. NULL = legacy/unset (no backfill).
ALTER TABLE ai_keys ADD COLUMN IF NOT EXISTS connection_name TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_keys_user_connection ON ai_keys(user_id, connection_name) WHERE connection_name IS NOT NULL;

-- InSales external-app installs (protocol: password = MD5(token + secret_key))
CREATE TABLE IF NOT EXISTS app_installs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    insales_id TEXT UNIQUE NOT NULL,
    shop_host TEXT NOT NULL,
    api_password_encrypted TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'installed', -- installed | uninstalled | pending_link
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    shop_id UUID REFERENCES shops(id) ON DELETE SET NULL,
    installed_at TIMESTAMPTZ DEFAULT NOW(),
    uninstalled_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    last_autologin_at TIMESTAMPTZ -- последний вход юзера из этого магазина (autologin); NULL = не входил
);

CREATE INDEX IF NOT EXISTS idx_app_installs_user ON app_installs(user_id);
CREATE INDEX IF NOT EXISTS idx_app_installs_status ON app_installs(status);
CREATE INDEX IF NOT EXISTS idx_app_installs_shop ON app_installs(shop_id);

-- Email templates (runtime-editable, seeded from embed defaults)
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

-- Backup log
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

-- Backup incidents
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

-- Audit log for MCP write-tool calls (args stored as hash only — PDN)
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

-- Idempotency keys for MCP create-* tools (client-supplied key → stored response, replay on retry)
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

-- Billing plans (admin-managed tariff grid; price=0 = billing bypass, monthly_limit=0 = unlimited,
-- max_ai_keys=0 = unlimited keys, pdn_lock = ПДн-защита включена принудительно)
CREATE TABLE IF NOT EXISTS plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT UNIQUE NOT NULL,
    price INTEGER NOT NULL,
    monthly_limit INTEGER NOT NULL,
    max_ai_keys INTEGER NOT NULL DEFAULT 0,
    pdn_lock BOOLEAN NOT NULL DEFAULT FALSE,
    allowed_tools TEXT DEFAULT '',
    is_default BOOLEAN DEFAULT FALSE,
    sort_order INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Per-shop plan assignment + trial/overage state (trial_used anchor: app_installs.insales_id)
ALTER TABLE shops ADD COLUMN IF NOT EXISTS plan_id UUID REFERENCES plans(id);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS next_plan_id UUID REFERENCES plans(id);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS trial_until TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT '';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS billing_monthly INTEGER;

-- Durable per-install state surviving uninstall (shops row is deleted on uninstall)
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS trial_used BOOLEAN DEFAULT FALSE;
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS overage_used TEXT DEFAULT '';
ALTER TABLE app_installs ADD COLUMN IF NOT EXISTS clean_months INTEGER NOT NULL DEFAULT 0;

-- Monthly tool-call counters keyed by insales_id (survives shop reinstall within the month)
CREATE TABLE IF NOT EXISTS usage_counters (
    insales_id TEXT NOT NULL,
    month TEXT NOT NULL,
    calls BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (insales_id, month)
);
