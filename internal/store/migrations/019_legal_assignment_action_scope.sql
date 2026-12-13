BEGIN;
CREATE OR REPLACE FUNCTION authz.current_action() RETURNS text
LANGUAGE sql STABLE
AS $body$ SELECT nullif(current_setting('app.action',true),'') $body$;
GRANT EXECUTE ON FUNCTION authz.current_action() TO hart_runtime;

-- Replace the broad coordinator policy from migration 018 with a request-operation
-- scoped exception. Coordinators can read/update a legal matter only while the
-- server has set the dedicated assign_legal_matter action for the assignment route.
DROP POLICY IF EXISTS legal_coordinator_assignment_scope ON legal.matters;
DROP POLICY IF EXISTS legal_coordinator_assignment_select_scope ON legal.matters;
DROP POLICY IF EXISTS legal_coordinator_assignment_update_scope ON legal.matters;
CREATE POLICY legal_coordinator_assignment_select_scope ON legal.matters
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
CREATE POLICY legal_coordinator_assignment_update_scope ON legal.matters
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
COMMIT;
