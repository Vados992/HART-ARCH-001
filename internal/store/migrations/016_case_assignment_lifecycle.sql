BEGIN;

CREATE OR REPLACE FUNCTION authz.current_subject() RETURNS text
LANGUAGE sql STABLE AS $$ SELECT nullif(current_setting('app.subject',true),'') $$;

ALTER TABLE authz.case_assignments
 ADD COLUMN IF NOT EXISTS relationship text NOT NULL DEFAULT 'case_management',
 ADD COLUMN IF NOT EXISTS assigned_by uuid,
 ADD COLUMN IF NOT EXISTS assigned_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN IF NOT EXISTS revoked_at timestamptz;
ALTER TABLE authz.case_assignments DROP CONSTRAINT IF EXISTS case_assignments_relationship_check;
ALTER TABLE authz.case_assignments ADD CONSTRAINT case_assignments_relationship_check
 CHECK(relationship IN ('case_management','social_support','legal_assistance','employment_support'));

ALTER TABLE authz.case_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.case_assignments FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS case_assignments_read_scope ON authz.case_assignments;
CREATE POLICY case_assignments_read_scope ON authz.case_assignments
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (user_id=authz.current_user_id() OR authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS case_assignments_manage_scope ON authz.case_assignments;
CREATE POLICY case_assignments_manage_scope ON authz.case_assignments
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS case_assignments_update_scope ON authz.case_assignments;
CREATE POLICY case_assignments_update_scope ON authz.case_assignments
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);

ALTER TABLE authz.veteran_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.veteran_assignments FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS veteran_assignments_read_scope ON authz.veteran_assignments;
CREATE POLICY veteran_assignments_read_scope ON authz.veteran_assignments
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (user_id=authz.current_user_id() OR authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS veteran_assignments_manage_scope ON authz.veteran_assignments;
CREATE POLICY veteran_assignments_manage_scope ON authz.veteran_assignments
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS veteran_assignments_update_scope ON authz.veteran_assignments;
CREATE POLICY veteran_assignments_update_scope ON authz.veteran_assignments
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);

DROP POLICY IF EXISTS support_cases_coordinator_queue_read ON public.support_cases;
CREATE POLICY support_cases_coordinator_queue_read ON public.support_cases
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS support_cases_coordinator_update ON public.support_cases;
CREATE POLICY support_cases_coordinator_update ON public.support_cases
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);
DROP POLICY IF EXISTS support_cases_assignee_update ON public.support_cases;
CREATE POLICY support_cases_assignee_update ON public.support_cases
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND assigned_to=authz.current_subject()
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND assigned_to=authz.current_subject()
);

GRANT SELECT,INSERT,UPDATE ON TABLE authz.case_assignments TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE authz.veteran_assignments TO hart_runtime;
GRANT UPDATE(assigned_to,status,updated_at) ON TABLE public.support_cases TO hart_runtime;

COMMIT;
