-- Reverse lookup is tenant + binding + policy first, newest references first.
CREATE INDEX idx_support_policy_cases
    ON support_case_anchors(tenant_id, binding_id, chunk_id, state, created_at DESC);
