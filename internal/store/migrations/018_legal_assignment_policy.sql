BEGIN;
DROP POLICY IF EXISTS legal_coordinator_assignment_scope ON legal.matters;
CREATE POLICY legal_coordinator_assignment_scope ON legal.matters
FOR ALL USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);

REVOKE INSERT,UPDATE ON TABLE legal.matters FROM hart_runtime;
GRANT INSERT(veteran_id,tenant_id,status,summary,matter_code) ON TABLE legal.matters TO hart_runtime;
GRANT UPDATE(assigned_to,status,updated_at) ON TABLE legal.matters TO hart_runtime;
COMMIT;
