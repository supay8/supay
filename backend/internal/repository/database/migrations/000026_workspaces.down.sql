-- Keep fiscal workspace data: rolling back while child workspaces exist would
-- lose their authorization/account relationship.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM tenants WHERE workspace_parent_id IS NOT NULL) THEN
  RAISE EXCEPTION 'cannot roll back while isolated workspaces exist';
 END IF;
END $$;
CREATE OR REPLACE VIEW tenant_memberships AS
    SELECT 'jwt'::text AS provider, u.id AS user_id, t.id AS tenant_id, m.role::text AS role
    FROM public.user_tenants m
    JOIN public.users u ON u.id = m.user_id AND u.is_active
    JOIN public.tenants t ON t.id = m.tenant_id AND t.is_active AND t.auth_organization_id IS NULL
    UNION ALL
    SELECT 'better_auth'::text, m.user_id, t.id, m.role
    FROM auth.members m
    JOIN public.tenants t ON t.auth_organization_id = m.organization_id AND t.is_active;
DROP TRIGGER trg_workspace_identity ON tenants;
DROP FUNCTION protect_workspace_identity();
DROP INDEX uq_workspace_account_mode;
ALTER TABLE tenants DROP COLUMN workspace_parent_id, DROP COLUMN sandbox;
