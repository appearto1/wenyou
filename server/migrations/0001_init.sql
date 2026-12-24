-- MTSEC Cloud AI Relay Station + Plugin Registry + Shared Edge Network
-- PostgreSQL 17 Schema (1 credit = 1,000,000 micro-credits, integer BIGINT only)

CREATE TABLE IF NOT EXISTS accounts (
    id              TEXT PRIMARY KEY,
    email           TEXT UNIQUE NOT NULL,
    display_name    TEXT NOT NULL,
    password_hash   TEXT NOT NULL,
    role            TEXT NOT NULL DEFAULT 'user', -- 'user' | 'admin'
    status          TEXT NOT NULL DEFAULT 'active', -- 'active' | 'suspended'
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspaces (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    kind                 TEXT NOT NULL, -- 'personal' | 'enterprise'
    owner_account_id     TEXT NOT NULL REFERENCES accounts(id),
    enterprise_lock      BOOLEAN NOT NULL DEFAULT FALSE,
    allow_community_pool BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspace_members (
    workspace_id    TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    account_id      TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    role            TEXT NOT NULL DEFAULT 'member', -- 'owner' | 'admin' | 'member'
    monthly_cap_micro BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, account_id)
);

CREATE TABLE IF NOT EXISTS api_keys (
    id                  TEXT PRIMARY KEY,
    account_id          TEXT NOT NULL REFERENCES accounts(id),
    workspace_id        TEXT NOT NULL REFERENCES workspaces(id),
    name                TEXT NOT NULL,
    key_hash            TEXT UNIQUE NOT NULL,
    key_prefix          TEXT NOT NULL,
    tier                TEXT NOT NULL DEFAULT 'official', -- official | economy | enterprise | community
    allowed_models      JSONB NOT NULL DEFAULT '[]'::jsonb,
    ip_allowlist        JSONB NOT NULL DEFAULT '[]'::jsonb,
    quota_limit_micro   BIGINT NOT NULL DEFAULT 0,
    quota_used_micro    BIGINT NOT NULL DEFAULT 0,
    rpm_limit           INT NOT NULL DEFAULT 300,
    tpm_limit           BIGINT NOT NULL DEFAULT 1000000,
    max_concurrency     INT NOT NULL DEFAULT 32,
    revoked             BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_api_keys_hash ON api_keys(key_hash);

CREATE TABLE IF NOT EXISTS link_devices (
    id                  TEXT PRIMARY KEY,
    account_id          TEXT NOT NULL REFERENCES accounts(id),
    active_workspace_id TEXT NOT NULL REFERENCES workspaces(id),
    device_name         TEXT NOT NULL,
    platform            TEXT NOT NULL,
    link_version        TEXT NOT NULL,
    token_hash          TEXT UNIQUE NOT NULL,
    revoked             BOOLEAN NOT NULL DEFAULT FALSE,
    last_seen_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS upstream_channels (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    driver_id           TEXT NOT NULL, -- 'native_http' | 'magpie_bridge'
    tier                TEXT NOT NULL, -- 'official' | 'economy' | 'enterprise'
    wire_protocol       TEXT NOT NULL, -- 'openai_chat' | 'openai_responses' | 'anthropic_messages'
    base_url            TEXT NOT NULL,
    encrypted_api_key   TEXT NOT NULL,
    plugin_id           TEXT NOT NULL DEFAULT '',
    model_mappings      JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority            INT NOT NULL DEFAULT 10,
    weight              INT NOT NULL DEFAULT 100,
    max_concurrency     INT NOT NULL DEFAULT 128,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS model_pricing_rules (
    model_id                  TEXT NOT NULL,
    tier                      TEXT NOT NULL,
    input_micro_per_m         BIGINT NOT NULL,
    cache_write_5m_micro_per_m BIGINT NOT NULL DEFAULT 0,
    cache_write_1h_micro_per_m BIGINT NOT NULL DEFAULT 0,
    cache_read_micro_per_m    BIGINT NOT NULL DEFAULT 0,
    output_micro_per_m        BIGINT NOT NULL,
    reasoning_micro_per_m     BIGINT NOT NULL DEFAULT 0,
    tool_call_micro           BIGINT NOT NULL DEFAULT 0,
    image_micro_each          BIGINT NOT NULL DEFAULT 0,
    video_micro_per_sec       BIGINT NOT NULL DEFAULT 0,
    long_context_threshold    BIGINT NOT NULL DEFAULT 200000,
    long_context_multiplier   DOUBLE PRECISION NOT NULL DEFAULT 2.0,
    peak_multiplier           DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    valley_multiplier         DOUBLE PRECISION NOT NULL DEFAULT 0.75,
    sharer_commission_bps     BIGINT NOT NULL DEFAULT 8000,
    upstream_cost_input_micro BIGINT NOT NULL DEFAULT 0,
    upstream_cost_out_micro   BIGINT NOT NULL DEFAULT 0,
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (model_id, tier)
);

CREATE TABLE IF NOT EXISTS plugin_registry (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    version         TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    author          TEXT NOT NULL DEFAULT 'mtsec',
    kind            TEXT NOT NULL, -- 'provider' | 'middleware' | 'hybrid'
    target_scope    TEXT NOT NULL, -- 'cloud_only' | 'client_only' | 'universal'
    sharable        BOOLEAN NOT NULL DEFAULT FALSE,
    entrypoint      TEXT NOT NULL,
    models          JSONB NOT NULL DEFAULT '[]'::jsonb,
    config_schema   JSONB NOT NULL DEFAULT '{}'::jsonb,
    artifact_sha256 TEXT NOT NULL,
    artifact_bytes  BYTEA,
    signature       TEXT NOT NULL,
    killed          BOOLEAN NOT NULL DEFAULT FALSE,
    published_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS edge_nodes (
    node_id          TEXT PRIMARY KEY,
    account_id       TEXT NOT NULL REFERENCES accounts(id),
    device_id        TEXT NOT NULL,
    models           JSONB NOT NULL DEFAULT '[]'::jsonb,
    max_concurrency  INT NOT NULL DEFAULT 2,
    hourly_token_cap BIGINT NOT NULL DEFAULT 500000,
    reputation_score INT NOT NULL DEFAULT 100,
    banned           BOOLEAN NOT NULL DEFAULT FALSE,
    online           BOOLEAN NOT NULL DEFAULT FALSE,
    last_heartbeat   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ledger_wallets (
    workspace_id             TEXT PRIMARY KEY REFERENCES workspaces(id),
    permanent_micro          BIGINT NOT NULL DEFAULT 0,
    promo_micro              BIGINT NOT NULL DEFAULT 0,
    reserved_micro           BIGINT NOT NULL DEFAULT 0,
    pending_earnings_micro   BIGINT NOT NULL DEFAULT 0,
    available_earnings_micro BIGINT NOT NULL DEFAULT 0,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS tri_party_settlements (
    id                  TEXT PRIMARY KEY,
    request_id          TEXT NOT NULL,
    buyer_workspace_id  TEXT NOT NULL,
    sharer_account_id   TEXT NOT NULL,
    edge_node_id        TEXT NOT NULL,
    total_micro         BIGINT NOT NULL,
    sharer_micro        BIGINT NOT NULL,
    platform_fee_micro  BIGINT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'pending', -- pending | matured | clawed_back | converted
    matures_at          TIMESTAMPTZ NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS usage_logs (
    request_id              TEXT PRIMARY KEY,
    account_id              TEXT NOT NULL,
    workspace_id            TEXT NOT NULL,
    api_key_id              TEXT NOT NULL DEFAULT '',
    link_device_id          TEXT NOT NULL DEFAULT '',
    model                   TEXT NOT NULL,
    ingress_protocol        TEXT NOT NULL,
    tier                    TEXT NOT NULL,
    upstream_id             TEXT NOT NULL,
    edge_node_id            TEXT NOT NULL DEFAULT '',
    sharer_account_id       TEXT NOT NULL DEFAULT '',
    input_tokens            BIGINT NOT NULL DEFAULT 0,
    cache_write_5m_tokens   BIGINT NOT NULL DEFAULT 0,
    cache_write_1h_tokens   BIGINT NOT NULL DEFAULT 0,
    cache_read_tokens       BIGINT NOT NULL DEFAULT 0,
    output_tokens           BIGINT NOT NULL DEFAULT 0,
    reasoning_tokens        BIGINT NOT NULL DEFAULT 0,
    tool_calls              BIGINT NOT NULL DEFAULT 0,
    total_micro             BIGINT NOT NULL DEFAULT 0,
    upstream_cost_micro     BIGINT NOT NULL DEFAULT 0,
    sharer_earning_micro    BIGINT NOT NULL DEFAULT 0,
    platform_fee_micro      BIGINT NOT NULL DEFAULT 0,
    status_code             INT NOT NULL,
    ttft_ms                 BIGINT NOT NULL DEFAULT 0,
    duration_ms             BIGINT NOT NULL DEFAULT 0,
    anti_cheat_flagged      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_usage_logs_ws_time ON usage_logs(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_usage_logs_sharer ON usage_logs(sharer_account_id, created_at DESC);
