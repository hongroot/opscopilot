ALTER TABLE audit_events ADD COLUMN IF NOT EXISTS canonical_payload TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_audit_events_tenant_id
  ON audit_events(tenant_id,id);
