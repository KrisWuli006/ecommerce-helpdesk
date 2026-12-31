DROP TABLE IF EXISTS support_case_anchors;
DROP INDEX IF EXISTS idx_support_operations_case;
ALTER TABLE support_operations DROP COLUMN case_scope;
