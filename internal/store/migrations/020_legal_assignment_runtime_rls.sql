BEGIN;
ALTER TABLE authz.veteran_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.veteran_assignments FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS veteran_assignment_read_scope ON authz.veteran_assignments;
DROP POLICY IF EXISTS veteran_assignment_write_scope ON authz.veteran_assignments;
DROP POLICY IF EXISTS veteran_assignment_update_scope ON authz.veteran_assignments;
CREATE POLICY veteran_assignment_read_scope ON authz.veteran_assignments
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (
  user_id=authz.current_user_id()
  OR (authz.current_purpose()='legal_assistance'
      AND authz.current_action()='assign_legal_matter'
      AND (authz.has_role('coordinator') OR authz.has_role('admin')))
 )
);
CREATE POLICY veteran_assignment_write_scope ON authz.veteran_assignments
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND relationship='legal_assistance'
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
CREATE POLICY veteran_assignment_update_scope ON authz.veteran_assignments
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND relationship='legal_assistance'
 AND authz.current_purpose()='legal_assistance'
 AND authz.current_action()='assign_legal_matter'
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
GRANT SELECT,INSERT,UPDATE ON TABLE authz.veteran_assignments TO hart_runtime;
DROP POLICY IF EXISTS legal_matter_coordinator_assign ON legal.matters;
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
