CREATE TABLE IF NOT EXISTS policy_rules (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    name TEXT NOT NULL,
    action TEXT NOT NULL,
    effect TEXT NOT NULL CHECK (effect IN ('allow','deny')),
    priority INTEGER NOT NULL CHECK (priority BETWEEN 0 AND 1000),
    subject_roles JSONB NOT NULL DEFAULT '[]'::jsonb,
    selectors JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    disabled_at TIMESTAMPTZ,
    UNIQUE (tenant_id, name, id)
);
CREATE INDEX IF NOT EXISTS idx_policy_rules_tenant_action_enabled
  ON policy_rules(tenant_id, action, enabled, priority DESC);
CREATE INDEX IF NOT EXISTS idx_policy_rules_tenant_created
  ON policy_rules(tenant_id, created_at DESC);

CREATE OR REPLACE FUNCTION protect_policy_rule_ledger() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'policy rules cannot be deleted';
    END IF;
    IF OLD.enabled = FALSE THEN
        RAISE EXCEPTION 'disabled policy rules are immutable';
    END IF;
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.name <> OLD.name OR
       NEW.action <> OLD.action OR NEW.effect <> OLD.effect OR NEW.priority <> OLD.priority OR
       NEW.subject_roles <> OLD.subject_roles OR NEW.selectors <> OLD.selectors OR
       NEW.created_by <> OLD.created_by OR NEW.created_at <> OLD.created_at THEN
        RAISE EXCEPTION 'policy rule definition is immutable; create a new rule instead';
    END IF;
    IF NEW.enabled <> FALSE OR NEW.disabled_at IS NULL THEN
        RAISE EXCEPTION 'policy rules may only be disabled';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS policy_rules_immutable ON policy_rules;
CREATE TRIGGER policy_rules_immutable
BEFORE UPDATE OR DELETE ON policy_rules
FOR EACH ROW EXECUTE FUNCTION protect_policy_rule_ledger();
