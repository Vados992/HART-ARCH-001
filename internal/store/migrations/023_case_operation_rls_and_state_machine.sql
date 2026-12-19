BEGIN;
-- Replace the legacy FOR ALL policy with purpose/action-specific operations.
DROP POLICY IF EXISTS support_cases_request_scope ON public.support_cases;
DROP POLICY IF EXISTS support_cases_owner_assignee_read ON public.support_cases;
DROP POLICY IF EXISTS support_cases_owner_create ON public.support_cases;
DROP POLICY IF EXISTS support_cases_owner_update ON public.support_cases;
DROP POLICY IF EXISTS support_cases_assignee_update ON public.support_cases;
DROP POLICY IF EXISTS support_cases_coordinator_update ON public.support_cases;

CREATE POLICY support_cases_owner_assignee_read ON public.support_cases
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (created_by=authz.current_subject() OR assigned_to=authz.current_subject())
);
CREATE POLICY support_cases_owner_create ON public.support_cases
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND created_by=authz.current_subject()
 AND authz.has_role('veteran')
);
CREATE POLICY support_cases_owner_update ON public.support_cases
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action()='update_case_status'
 AND created_by=authz.current_subject()
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action()='update_case_status'
 AND created_by=authz.current_subject()
);
CREATE POLICY support_cases_assignee_update ON public.support_cases
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action()='update_case_status'
 AND assigned_to=authz.current_subject()
 AND EXISTS(SELECT 1 FROM authz.case_assignments ca
            WHERE ca.case_id=support_cases.id AND ca.user_id=authz.current_user_id()
              AND ca.tenant_id=authz.current_tenant_id() AND ca.active=true)
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action()='update_case_status'
 AND assigned_to=authz.current_subject()
 AND EXISTS(SELECT 1 FROM authz.case_assignments ca
            WHERE ca.case_id=support_cases.id AND ca.user_id=authz.current_user_id()
              AND ca.tenant_id=authz.current_tenant_id() AND ca.active=true)
);
CREATE POLICY support_cases_coordinator_update ON public.support_cases
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action() IN ('assign_case','update_case_status')
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='case_management'
 AND authz.current_action() IN ('assign_case','update_case_status')
 AND (authz.has_role('coordinator') OR authz.has_role('admin'))
);

CREATE OR REPLACE FUNCTION public.enforce_support_case_transition() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,public,authz,veteran
AS $body$
DECLARE
 owner_request boolean;
 coordinator_request boolean;
 assigned_staff_request boolean;
 assignment_valid boolean;
 next_status_valid boolean;
BEGIN
 IF authz.current_purpose()<>'case_management' THEN
  RAISE EXCEPTION 'case update requires case_management purpose' USING ERRCODE='42501';
 END IF;
 owner_request := OLD.created_by=authz.current_subject();
 coordinator_request := authz.has_role('coordinator') OR authz.has_role('admin');

 IF authz.current_action()='assign_case' THEN
  IF NOT coordinator_request OR NEW.status NOT IN (OLD.status,'in_progress')
     OR (OLD.status='open' AND NEW.status NOT IN ('open','in_progress'))
     OR OLD.status IN ('closed') THEN
   RAISE EXCEPTION 'case assignment operation is not permitted' USING ERRCODE='42501';
  END IF;
  IF NEW.assigned_to IS NULL THEN
   RAISE EXCEPTION 'case assignment requires an assignee' USING ERRCODE='23514';
  END IF;
  SELECT EXISTS(
   SELECT 1
   FROM authz.identities assignee
   JOIN authz.case_assignments ca ON ca.user_id=assignee.user_id
   JOIN authz.user_roles ur ON ur.user_id=assignee.user_id
      AND (ur.tenant_id IS NULL OR ur.tenant_id=assignee.tenant_id)
   JOIN authz.roles role ON role.id=ur.role_id
   WHERE assignee.subject=NEW.assigned_to
     AND assignee.tenant_id=OLD.tenant_id AND assignee.active=true
     AND ca.case_id=OLD.id AND ca.tenant_id=OLD.tenant_id AND ca.active=true
     AND (
      (ca.relationship='case_management' AND role.code='coordinator')
      OR (ca.relationship='social_support' AND role.code='social_worker' AND OLD.category IN ('social','navigation'))
      OR (ca.relationship='legal_assistance' AND role.code='legal_advisor' AND OLD.category='legal')
      OR (ca.relationship='employment_support' AND role.code='employer_partner' AND OLD.category='employment')
     )
     AND EXISTS(
      SELECT 1 FROM authz.identities owner_identity
      JOIN veteran.profiles vp ON vp.user_id=owner_identity.user_id AND vp.tenant_id=owner_identity.tenant_id
      JOIN authz.veteran_assignments va ON va.veteran_id=vp.id
       AND va.user_id=assignee.user_id AND va.tenant_id=OLD.tenant_id
       AND va.relationship=ca.relationship AND va.active=true
      WHERE owner_identity.subject=OLD.created_by
        AND owner_identity.tenant_id=OLD.tenant_id AND owner_identity.active=true
     )
  ) INTO assignment_valid;
  IF NOT assignment_valid THEN
   RAISE EXCEPTION 'assignee identity, role, category or veteran assignment is invalid' USING ERRCODE='42501';
  END IF;
 ELSIF authz.current_action()='update_case_status' THEN
  IF NEW.assigned_to IS DISTINCT FROM OLD.assigned_to THEN
   RAISE EXCEPTION 'status operation cannot change case assignment' USING ERRCODE='42501';
  END IF;
  IF owner_request AND NOT coordinator_request THEN
   next_status_valid := NEW.status='closed' AND OLD.status IN ('open','waiting','resolved');
  ELSIF coordinator_request THEN
   next_status_valid :=
    (OLD.status='open' AND NEW.status IN ('in_progress','closed'))
    OR (OLD.status='in_progress' AND NEW.status IN ('waiting','resolved'))
    OR (OLD.status='waiting' AND NEW.status IN ('in_progress','resolved'))
    OR (OLD.status='resolved' AND NEW.status IN ('in_progress','closed'));
  ELSE
   SELECT EXISTS(
    SELECT 1 FROM authz.case_assignments ca
    JOIN authz.user_roles ur ON ur.user_id=ca.user_id
      AND (ur.tenant_id IS NULL OR ur.tenant_id=authz.current_tenant_id())
    JOIN authz.roles role ON role.id=ur.role_id
    WHERE ca.case_id=OLD.id AND ca.user_id=authz.current_user_id()
      AND ca.tenant_id=authz.current_tenant_id() AND ca.active=true
      AND (
       (ca.relationship='social_support' AND role.code='social_worker' AND OLD.category IN ('social','navigation'))
       OR (ca.relationship='legal_assistance' AND role.code='legal_advisor' AND OLD.category='legal')
       OR (ca.relationship='employment_support' AND role.code='employer_partner' AND OLD.category='employment')
      )
   ) INTO assigned_staff_request;
   next_status_valid := assigned_staff_request AND (
    (OLD.status='open' AND NEW.status='in_progress')
    OR (OLD.status='in_progress' AND NEW.status IN ('waiting','resolved'))
    OR (OLD.status='waiting' AND NEW.status IN ('in_progress','resolved'))
    OR (OLD.status='resolved' AND NEW.status='in_progress')
   );
  END IF;
  IF NOT next_status_valid THEN
   RAISE EXCEPTION 'case status transition is not permitted for this actor' USING ERRCODE='42501';
  END IF;
 ELSE
  RAISE EXCEPTION 'unknown case operation action' USING ERRCODE='42501';
 END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS support_case_transition_guard ON public.support_cases;
CREATE TRIGGER support_case_transition_guard
BEFORE UPDATE OF status,assigned_to ON public.support_cases
FOR EACH ROW EXECUTE FUNCTION public.enforce_support_case_transition();

REVOKE INSERT,UPDATE ON TABLE public.support_cases FROM hart_runtime;
REVOKE UPDATE(assigned_to,status,updated_at) ON TABLE public.support_cases FROM hart_runtime;
GRANT SELECT ON TABLE public.support_cases TO hart_runtime;
GRANT INSERT(id,tenant_id,created_by,title,description,category) ON TABLE public.support_cases TO hart_runtime;
GRANT UPDATE(assigned_to,status) ON TABLE public.support_cases TO hart_runtime;
COMMIT;
