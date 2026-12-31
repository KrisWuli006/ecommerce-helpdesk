-- No Amazon password, login cookie, authorization code, or plaintext tokens.
CREATE TABLE support_merchant_grants (
    scope VARCHAR(64) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    binding_id VARCHAR(64) NOT NULL,
    version VARCHAR(36) NOT NULL,
    state VARCHAR(20) NOT NULL,
    sealed TEXT NOT NULL DEFAULT '',
    seat_keys TEXT NOT NULL DEFAULT '[]',
    authorized_at TIMESTAMPTZ NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_merchant_grant_tenant ON support_merchant_grants(tenant_id,binding_id);

CREATE TABLE support_merchant_flows (
    scope VARCHAR(64) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    binding_id VARCHAR(64) NOT NULL,
    user_id VARCHAR(80) NOT NULL,
    browser_hash VARCHAR(64) NOT NULL UNIQUE,
    state_hash VARCHAR(64) NOT NULL,
    phase VARCHAR(12) NOT NULL,
    basis VARCHAR(36) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_merchant_flow_expiry ON support_merchant_flows(expires_at);

CREATE TABLE support_merchant_events (
    id VARCHAR(36) PRIMARY KEY,
    scope VARCHAR(64) NOT NULL,
    tenant_id BIGINT NOT NULL,
    binding_id VARCHAR(64) NOT NULL,
    actor_id VARCHAR(80) NOT NULL,
    action VARCHAR(24) NOT NULL,
    seat_count INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_merchant_events_scope ON support_merchant_events(scope,created_at);
