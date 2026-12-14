CREATE TABLE personal_sandboxes (
    provider varchar(20) NOT NULL,
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, user_id),
    CONSTRAINT chk_personal_sandbox_provider CHECK (provider IN ('jwt', 'better_auth'))
);

CREATE FUNCTION protect_personal_sandbox() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE tenant tenants;
BEGIN
    IF TG_OP = 'UPDATE' AND (
        NEW.provider IS DISTINCT FROM OLD.provider
        OR NEW.user_id IS DISTINCT FROM OLD.user_id
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
    ) THEN
        RAISE EXCEPTION 'personal sandbox identity is immutable' USING ERRCODE = '23000';
    END IF;
    SELECT * INTO tenant FROM tenants WHERE id = NEW.tenant_id FOR KEY SHARE;
    IF NOT FOUND OR NOT tenant.sandbox OR tenant.workspace_parent_id IS NOT NULL THEN
        RAISE EXCEPTION 'personal sandbox must reference a root sandbox tenant' USING ERRCODE = '23000';
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER trg_protect_personal_sandbox
    BEFORE INSERT OR UPDATE ON personal_sandboxes
    FOR EACH ROW EXECUTE FUNCTION protect_personal_sandbox();

CREATE OR REPLACE VIEW tenant_memberships AS
    SELECT 'jwt'::text AS provider, u.id AS user_id, t.id AS tenant_id, m.role::text AS role
    FROM public.user_tenants m
    JOIN public.users u ON u.id = m.user_id AND u.is_active
    JOIN public.tenants root ON root.id = m.tenant_id AND root.is_active AND root.auth_organization_id IS NULL AND root.workspace_parent_id IS NULL
    JOIN public.tenants t ON COALESCE(t.workspace_parent_id, t.id) = root.id AND t.is_active AND NOT t.sandbox
    UNION ALL
    SELECT 'better_auth'::text, m.user_id, t.id, m.role
    FROM auth.members m
    JOIN public.tenants root ON root.auth_organization_id = m.organization_id AND root.is_active
    JOIN public.tenants t ON COALESCE(t.workspace_parent_id, t.id) = root.id AND t.is_active AND NOT t.sandbox
    UNION ALL
    SELECT ps.provider, ps.user_id, t.id, 'owner'::text
    FROM public.personal_sandboxes ps
    JOIN public.users u ON ps.provider = 'jwt' AND u.id = ps.user_id AND u.is_active
    JOIN public.tenants t ON t.id = ps.tenant_id AND t.is_active AND t.sandbox
    UNION ALL
    SELECT ps.provider, ps.user_id, t.id, 'owner'::text
    FROM public.personal_sandboxes ps
    JOIN auth.users u ON ps.provider = 'better_auth' AND u.id = ps.user_id
    JOIN public.tenants t ON t.id = ps.tenant_id AND t.is_active AND t.sandbox;

COMMENT ON VIEW tenant_memberships IS
    'Derived access projection. Business workspaces follow JWT/Better Auth memberships; personal sandbox access is keyed by provider and user. Legacy per-company sandboxes are not inherited.';
