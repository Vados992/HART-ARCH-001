BEGIN;
ALTER TABLE authz.roles DROP CONSTRAINT IF EXISTS roles_code_check;
ALTER TABLE authz.roles ADD CONSTRAINT roles_code_check
 CHECK(code IN ('veteran','coordinator','clinician','psychologist','social_worker','legal_advisor','employer_partner','admin','auditor','analytics_service','partner_verifier','opportunity_publisher'));
INSERT INTO authz.roles(code,description)
 VALUES('opportunity_publisher','Trusted employment opportunity publisher')
 ON CONFLICT(code) DO NOTHING;

DROP POLICY IF EXISTS employment_opportunity_directory_read ON employment.opportunities;
CREATE POLICY employment_opportunity_directory_read ON employment.opportunities
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (
  authz.has_role('opportunity_publisher')
  OR (
   active=true
   AND (authz.has_role('veteran') OR authz.has_role('coordinator')
        OR authz.has_role('employer_partner') OR authz.has_role('admin')
        OR authz.has_role('auditor'))
  )
 )
);
DROP POLICY IF EXISTS employment_opportunity_publisher_insert ON employment.opportunities;
CREATE POLICY employment_opportunity_publisher_insert ON employment.opportunities
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND active=false
 AND authz.has_role('opportunity_publisher')
);
DROP POLICY IF EXISTS employment_opportunity_publisher_update ON employment.opportunities;
CREATE POLICY employment_opportunity_publisher_update ON employment.opportunities
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('opportunity_publisher')
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('opportunity_publisher')
);
REVOKE INSERT,UPDATE ON TABLE employment.opportunities FROM hart_runtime;
GRANT INSERT(tenant_id,title,description,active) ON TABLE employment.opportunities TO hart_runtime;
GRANT UPDATE(title,description,active) ON TABLE employment.opportunities TO hart_runtime;
COMMIT;
