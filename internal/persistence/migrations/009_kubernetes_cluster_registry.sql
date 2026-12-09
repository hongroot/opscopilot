CREATE TABLE IF NOT EXISTS kubernetes_clusters (
    tenant_id TEXT NOT NULL,
    cluster_id TEXT NOT NULL CHECK (cluster_id ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    display_name TEXT NOT NULL CHECK (length(display_name) BETWEEN 1 AND 120),
    credential_ref TEXT NOT NULL CHECK (credential_ref ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    disabled_at TIMESTAMPTZ,
    PRIMARY KEY (tenant_id,cluster_id)
);
CREATE INDEX IF NOT EXISTS idx_kubernetes_clusters_tenant_enabled
  ON kubernetes_clusters(tenant_id,enabled,created_at DESC);

CREATE OR REPLACE FUNCTION protect_kubernetes_cluster_registry() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'Kubernetes cluster registry rows cannot be deleted';
    END IF;
    IF OLD.enabled = FALSE THEN
        RAISE EXCEPTION 'disabled Kubernetes cluster records are immutable';
    END IF;
    IF NEW.tenant_id <> OLD.tenant_id OR NEW.cluster_id <> OLD.cluster_id OR
       NEW.display_name <> OLD.display_name OR NEW.credential_ref <> OLD.credential_ref OR
       NEW.created_by <> OLD.created_by OR NEW.created_at <> OLD.created_at THEN
        RAISE EXCEPTION 'Kubernetes cluster identity is immutable';
    END IF;
    IF NEW.enabled <> FALSE OR NEW.disabled_at IS NULL THEN
        RAISE EXCEPTION 'Kubernetes clusters may only be disabled';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS kubernetes_clusters_immutable ON kubernetes_clusters;
CREATE TRIGGER kubernetes_clusters_immutable
BEFORE UPDATE OR DELETE ON kubernetes_clusters
FOR EACH ROW EXECUTE FUNCTION protect_kubernetes_cluster_registry();
