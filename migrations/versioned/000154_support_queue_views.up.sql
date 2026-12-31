-- Views are reusable enum filters. No messages, names, saved searches or order IDs.
CREATE TABLE support_queue_views (
  id VARCHAR(36) PRIMARY KEY,
  tenant_id BIGINT NOT NULL,
  binding_id VARCHAR(64) NOT NULL,
  scope VARCHAR(64) NOT NULL,
  creator VARCHAR(80) NOT NULL,
  visibility VARCHAR(8) NOT NULL,
  intent VARCHAR(16) NOT NULL,
  ownership VARCHAR(16) NOT NULL,
  urgency VARCHAR(16) NOT NULL,
  handoff VARCHAR(16) NOT NULL,
  ordering VARCHAR(16) NOT NULL,
  signature VARCHAR(64) NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_support_queue_views_store ON support_queue_views(scope, visibility, creator, created_at);
