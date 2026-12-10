-- ============================================================
-- USER SESSIONS (untuk force logout & audit)
-- ============================================================
CREATE TABLE user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip_address INET,
    user_agent TEXT,
    firebase_token_hash VARCHAR(64),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    last_active_at TIMESTAMPTZ DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '12 hours'),
    revoked_at TIMESTAMPTZ,
    revoked_reason VARCHAR(50)
);

CREATE INDEX idx_sessions_user
    ON user_sessions(user_id, last_active_at DESC)
    WHERE revoked_at IS NULL;
CREATE INDEX idx_sessions_expiry
    ON user_sessions(expires_at)
    WHERE revoked_at IS NULL;

-- ============================================================
-- API KEYS (untuk integrasi eksternal)
-- ============================================================
CREATE TABLE api_keys (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    key_hash VARCHAR(64) UNIQUE NOT NULL,     -- SHA-256
    key_prefix VARCHAR(10) NOT NULL,          -- 'sk_live_abc' untuk display
    user_id BIGINT REFERENCES users(id),
    store_id BIGINT REFERENCES stores(id),
    scopes TEXT[] DEFAULT '{}',
    is_active BOOLEAN DEFAULT TRUE,
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_api_keys_active
    ON api_keys(key_hash)
    WHERE is_active = TRUE;

-- ============================================================
-- LOGIN ATTEMPTS (brute force protection)
-- ============================================================
CREATE TABLE login_attempts (
    id BIGSERIAL PRIMARY KEY,
    identifier VARCHAR(255) NOT NULL,         -- email atau phone
    ip_address INET,
    user_agent TEXT,
    success BOOLEAN NOT NULL,
    failure_reason VARCHAR(100),
    user_id BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_login_attempts_identifier
    ON login_attempts(identifier, created_at DESC);
CREATE INDEX idx_login_attempts_failed
    ON login_attempts(identifier, created_at)
    WHERE success = FALSE;
CREATE INDEX idx_login_attempts_ip
    ON login_attempts(ip_address, created_at DESC);
