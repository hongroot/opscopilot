CREATE TABLE IF NOT EXISTS task_approvals (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    task_id TEXT NOT NULL,
    requester_subject TEXT NOT NULL,
    risk_level TEXT NOT NULL CHECK (risk_level IN ('low','medium','high','critical')),
    rationale TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','approved','rejected','expired','revoked')),
    approver_subject TEXT,
    decision_reason TEXT,
    requested_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    decided_at TIMESTAMPTZ,
    CONSTRAINT task_approvals_task_tenant_fk
      FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE RESTRICT
);
CREATE INDEX IF NOT EXISTS idx_task_approvals_tenant_status_requested
  ON task_approvals(tenant_id, status, requested_at DESC);
CREATE INDEX IF NOT EXISTS idx_task_approvals_tenant_task
  ON task_approvals(tenant_id, task_id, requested_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_task_approvals_one_pending_per_task
  ON task_approvals(tenant_id, task_id) WHERE status = 'pending';

CREATE OR REPLACE FUNCTION protect_task_approval_ledger() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'approval ledger rows cannot be deleted';
    END IF;
    IF OLD.status <> 'pending' THEN
        RAISE EXCEPTION 'decided approvals are immutable';
    END IF;
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR
       NEW.task_id <> OLD.task_id OR NEW.requester_subject <> OLD.requester_subject OR
       NEW.risk_level <> OLD.risk_level OR NEW.rationale <> OLD.rationale OR
       NEW.requested_at <> OLD.requested_at OR NEW.expires_at <> OLD.expires_at THEN
        RAISE EXCEPTION 'approval request identity is immutable';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS task_approvals_immutable_identity ON task_approvals;
CREATE TRIGGER task_approvals_immutable_identity
BEFORE UPDATE OR DELETE ON task_approvals
FOR EACH ROW EXECUTE FUNCTION protect_task_approval_ledger();
