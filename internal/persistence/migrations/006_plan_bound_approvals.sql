ALTER TABLE tasks ADD COLUMN IF NOT EXISTS plan_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_plan_digest_format;
ALTER TABLE tasks ADD CONSTRAINT tasks_plan_digest_format
  CHECK (plan_digest = '' OR plan_digest ~ '^[0-9a-f]{64}$');

ALTER TABLE task_approvals ADD COLUMN IF NOT EXISTS plan_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE task_approvals ADD COLUMN IF NOT EXISTS risk_tier TEXT NOT NULL DEFAULT 'L2';
ALTER TABLE task_approvals DROP CONSTRAINT IF EXISTS task_approvals_risk_tier_check;
ALTER TABLE task_approvals ADD CONSTRAINT task_approvals_risk_tier_check
  CHECK (risk_tier IN ('L0','L1','L2','L3'));
ALTER TABLE task_approvals DROP CONSTRAINT IF EXISTS task_approvals_plan_digest_format;
ALTER TABLE task_approvals ADD CONSTRAINT task_approvals_plan_digest_format
  CHECK (plan_digest = '' OR plan_digest ~ '^[0-9a-f]{64}$');

CREATE OR REPLACE FUNCTION protect_task_plan() RETURNS trigger AS $$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR
       NEW.created_by_subject <> OLD.created_by_subject OR NEW.task_type <> OLD.task_type OR
       NEW.description <> OLD.description OR NEW.parameters <> OLD.parameters OR
       NEW.plan_digest <> OLD.plan_digest OR NEW.created_at <> OLD.created_at THEN
        RAISE EXCEPTION 'task plan is immutable after creation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS tasks_immutable_plan ON tasks;
CREATE TRIGGER tasks_immutable_plan
BEFORE UPDATE ON tasks
FOR EACH ROW EXECUTE FUNCTION protect_task_plan();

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
       NEW.risk_level <> OLD.risk_level OR NEW.risk_tier <> OLD.risk_tier OR
       NEW.plan_digest <> OLD.plan_digest OR NEW.rationale <> OLD.rationale OR
       NEW.requested_at <> OLD.requested_at OR NEW.expires_at <> OLD.expires_at THEN
        RAISE EXCEPTION 'approval request identity is immutable';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
