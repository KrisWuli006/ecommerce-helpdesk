-- The first inbox release used the same migration number as the upstream
-- signing-key migration. Cover either upgrade path without dropping data,
-- resetting a secret or changing the data in the operation ledger.
-- A private singleton, separate from operator-readable system settings.
-- Redis workers provision it only if no signing key is configured.
CREATE TABLE IF NOT EXISTS asynq_signing_key (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    secret BYTEA NOT NULL CHECK (octet_length(secret) = 32)
);

-- No chat content or credentials. NULL releases a reservation after reconciliation.
CREATE TABLE IF NOT EXISTS support_operations (
 request_id VARCHAR(36) PRIMARY KEY,
 tenant_id BIGINT NOT NULL,
 user_id VARCHAR(80) NOT NULL,
 binding_id VARCHAR(64) NOT NULL,
 agent_id BIGINT NOT NULL,
 conversation_id BIGINT NOT NULL,
 scope VARCHAR(64) NOT NULL,
 kind VARCHAR(16) NOT NULL,
 state VARCHAR(16) NOT NULL,
 message_id BIGINT NOT NULL DEFAULT 0,
 body_mac VARCHAR(64) NOT NULL,
 intent_mac VARCHAR(64) NOT NULL,
 revision VARCHAR(64) NOT NULL,
 lock_slot VARCHAR(64) UNIQUE,
 revision_slot VARCHAR(64) UNIQUE,
 reviewed_by VARCHAR(80) NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL,
 updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_support_operations_owner ON support_operations(tenant_id,binding_id,user_id,conversation_id,created_at);
