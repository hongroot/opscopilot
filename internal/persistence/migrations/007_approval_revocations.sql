CREATE TABLE IF NOT EXISTS approval_revocations (
    approval_id TEXT PRIMARY KEY REFERENCES task_approvals(id) ON DELETE RESTRICT,
    tenant_id TEXT NOT NULL,
    revoked_by_subject TEXT NOT NULL,
    reason TEXT NOT NULL,
    revoked_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_approval_revocations_tenant_time
  ON approval_revocations(tenant_id, revoked_at DESC);

CREATE OR REPLACE FUNCTION reject_approval_revocation_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'approval revocation records are append-only';
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS approval_revocations_no_update_delete ON approval_revocations;
CREATE TRIGGER approval_revocations_no_update_delete
BEFORE UPDATE OR DELETE ON approval_revocations
FOR EACH ROW EXECUTE FUNCTION reject_approval_revocation_mutation();
