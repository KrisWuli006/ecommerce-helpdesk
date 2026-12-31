-- Compact, append-only handoff. No message text, order number, email or draft.
-- A prior ledger row without the new, store-specific scope is never inferred.
ALTER TABLE support_operations ADD COLUMN case_scope VARCHAR(64) NOT NULL DEFAULT '';
CREATE INDEX idx_support_operations_case ON support_operations(case_scope,created_at);
CREATE TABLE support_case_anchors (
    scope VARCHAR(64) NOT NULL,
    seq BIGINT NOT NULL CHECK (seq > 0),
    tenant_id BIGINT NOT NULL,
    binding_id VARCHAR(64) NOT NULL,
    conversation_id BIGINT NOT NULL,
    actor_id VARCHAR(80) NOT NULL,
    slot VARCHAR(24) NOT NULL,
    state VARCHAR(16) NOT NULL,
    chunk_id VARCHAR(64) NOT NULL DEFAULT '',
    digest VARCHAR(64) NOT NULL DEFAULT '',
    incoming_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(scope,seq)
);
CREATE INDEX idx_support_case_slots ON support_case_anchors(scope,slot,seq);
CREATE INDEX idx_support_case_cleanup ON support_case_anchors(tenant_id,binding_id,conversation_id);
