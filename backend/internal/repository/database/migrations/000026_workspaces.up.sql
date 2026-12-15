-- Each workspace reuses the existing tenant boundary, including composite FKs,
-- object storage paths, fiscal counters, queue payloads and API usage records.
ALTER TABLE tenants ADD COLUMN sandbox boolean NOT NULL DEFAULT false;
ALTER TABLE tenants ADD COLUMN workspace_parent_id uuid REFERENCES tenants(id);
ALTER TABLE tenants ADD CONSTRAINT chk_workspace_parent CHECK (workspace_parent_id IS DISTINCT FROM id);
CREATE UNIQUE INDEX uq_workspace_account_mode ON tenants ((COALESCE(workspace_parent_id, id)), sandbox);

CREATE FUNCTION protect_workspace_identity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent tenants;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.sandbox IS DISTINCT FROM OLD.sandbox OR NEW.workspace_parent_id IS DISTINCT FROM OLD.workspace_parent_id THEN
            RAISE EXCEPTION 'workspace identity and mode are immutable' USING ERRCODE = '23000';
        END IF;
    END IF;
    IF NEW.workspace_parent_id IS NOT NULL THEN
        SELECT * INTO parent FROM tenants WHERE id = NEW.workspace_parent_id FOR KEY SHARE;
        IF NOT FOUND OR parent.workspace_parent_id IS NOT NULL OR parent.sandbox = NEW.sandbox OR NEW.auth_organization_id IS NOT NULL THEN
            RAISE EXCEPTION 'invalid workspace account' USING ERRCODE = '23000';
        END IF;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER trg_workspace_identity BEFORE INSERT OR UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION protect_workspace_identity();

CREATE OR REPLACE VIEW tenant_memberships AS
    SELECT 'jwt'::text AS provider, u.id AS user_id, t.id AS tenant_id, m.role::text AS role
    FROM public.user_tenants m
    JOIN public.users u ON u.id = m.user_id AND u.is_active
    JOIN public.tenants root ON root.id = m.tenant_id AND root.is_active AND root.auth_organization_id IS NULL AND root.workspace_parent_id IS NULL
    JOIN public.tenants t ON COALESCE(t.workspace_parent_id, t.id) = root.id AND t.is_active
    UNION ALL
    SELECT 'better_auth'::text, m.user_id, t.id, m.role
    FROM auth.members m
    JOIN public.tenants root ON root.auth_organization_id = m.organization_id AND root.is_active
    JOIN public.tenants t ON COALESCE(t.workspace_parent_id, t.id) = root.id AND t.is_active;
