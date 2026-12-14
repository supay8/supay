DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM personal_sandboxes) THEN
        RAISE EXCEPTION 'cannot roll back while personal sandboxes exist';
    END IF;
END $$;

DROP VIEW tenant_memberships;
DROP TRIGGER trg_protect_personal_sandbox ON personal_sandboxes;
DROP FUNCTION protect_personal_sandbox();
DROP TABLE personal_sandboxes;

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

COMMENT ON VIEW tenant_memberships IS
    'Derived access projection. JWT: public.user_tenants; cloud: auth.members. Provider is part of identity. Never write/synchronize this view.';
