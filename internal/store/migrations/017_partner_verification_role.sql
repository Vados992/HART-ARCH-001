BEGIN;
ALTER TABLE authz.roles DROP CONSTRAINT IF EXISTS roles_code_check;
ALTER TABLE authz.roles ADD CONSTRAINT roles_code_check
 CHECK(code IN ('veteran','coordinator','clinician','psychologist','social_worker','legal_advisor','employer_partner','admin','auditor','analytics_service','partner_verifier'));
INSERT INTO authz.roles(code,description)
 VALUES('partner_verifier','Trusted partner registry verification operator')
 ON CONFLICT(code) DO NOTHING;

DROP POLICY IF EXISTS verified_partner_directory_read ON partners.organizations;
CREATE POLICY verified_partner_directory_read ON partners.organizations
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (
  authz.has_role('partner_verifier')
  OR (
   verified_at IS NOT NULL
   AND (authz.has_role('veteran') OR authz.has_role('coordinator')
        OR authz.has_role('social_worker') OR authz.has_role('legal_advisor')
        OR authz.has_role('employer_partner') OR authz.has_role('admin')
        OR authz.has_role('auditor'))
  )
 )
);
DROP POLICY IF EXISTS partner_registry_insert_scope ON partners.organizations;
CREATE POLICY partner_registry_insert_scope ON partners.organizations
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND verified_at IS NULL
 AND authz.has_role('partner_verifier')
);
DROP POLICY IF EXISTS partner_registry_update_scope ON partners.organizations;
CREATE POLICY partner_registry_update_scope ON partners.organizations
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('partner_verifier')
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('partner_verifier')
);
REVOKE INSERT,UPDATE ON TABLE partners.organizations FROM hart_runtime;
GRANT INSERT(tenant_id,name,service_types) ON TABLE partners.organizations TO hart_runtime;
GRANT UPDATE(name,service_types,verified_at) ON TABLE partners.organizations TO hart_runtime;
COMMIT;
