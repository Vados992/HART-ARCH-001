BEGIN;
ALTER TABLE employment.opportunities ENABLE ROW LEVEL SECURITY;
ALTER TABLE employment.opportunities FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS employment_opportunity_directory_read ON employment.opportunities;
CREATE POLICY employment_opportunity_directory_read ON employment.opportunities
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND active=true
 AND (authz.has_role('veteran') OR authz.has_role('coordinator')
      OR authz.has_role('employer_partner') OR authz.has_role('admin')
      OR authz.has_role('auditor'))
);
CREATE INDEX IF NOT EXISTS employment_opportunities_tenant_active_idx
 ON employment.opportunities(tenant_id,title) WHERE active=true;
GRANT USAGE ON SCHEMA employment TO hart_runtime;
GRANT SELECT ON TABLE employment.opportunities TO hart_runtime;
COMMIT;
