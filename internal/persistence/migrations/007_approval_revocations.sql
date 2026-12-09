CREATE UNIQUE INDEX IF NOT EXISTS idx_task_approvals_tenant_id
  ON task_approvals(tenant_id,id);

CREATE TABLE IF NOT EXISTS approval_revocations (
    approval_id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    revoked_by_subject TEXT NOT NULL CHECK (length(revoked_by_subject) > 0),
    reason TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 2000),
    revoked_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT approval_revocations_tenant_approval_fk
      FOREIGN KEY (tenant_id,approval_id) REFERENCES task_approvals(tenant_id,id) ON DELETE RESTRICT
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
