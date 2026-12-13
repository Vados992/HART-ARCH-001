BEGIN;
ALTER TABLE partners.organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE partners.organizations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS verified_partner_directory_read ON partners.organizations;
CREATE POLICY verified_partner_directory_read ON partners.organizations
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND verified_at IS NOT NULL
 AND (
  authz.has_role('veteran') OR authz.has_role('coordinator')
  OR authz.has_role('social_worker') OR authz.has_role('legal_advisor')
  OR authz.has_role('employer_partner') OR authz.has_role('admin') OR authz.has_role('auditor')
 )
);
GRANT USAGE ON SCHEMA partners TO hart_runtime;
GRANT SELECT ON TABLE partners.organizations TO hart_runtime;
COMMIT;
