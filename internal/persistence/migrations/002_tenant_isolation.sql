ALTER TABLE tasks ADD COLUMN IF NOT EXISTS tenant_id TEXT;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS created_by_subject TEXT;
UPDATE tasks SET tenant_id = 'legacy-unscoped', created_by_subject = 'system-migration'
WHERE tenant_id IS NULL OR created_by_subject IS NULL;
ALTER TABLE tasks ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE tasks ALTER COLUMN created_by_subject SET NOT NULL;

ALTER TABLE task_events ADD COLUMN IF NOT EXISTS tenant_id TEXT;
UPDATE task_events e SET tenant_id = t.tenant_id
FROM tasks t WHERE t.id = e.task_id AND e.tenant_id IS NULL;
ALTER TABLE task_events ALTER COLUMN tenant_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_tasks_tenant_created_at ON tasks(tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tasks_tenant_status_created_at ON tasks(tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_task_events_tenant_task_created ON task_events(tenant_id, task_id, created_at);
