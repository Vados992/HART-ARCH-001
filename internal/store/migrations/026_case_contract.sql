BEGIN;
ALTER TABLE authz.roles DROP CONSTRAINT roles_code_check;
ALTER TABLE authz.roles ADD CONSTRAINT roles_code_check CHECK (code IN
 ('veteran','coordinator','clinician','psychologist','social_worker','legal_advisor','employer_partner','admin','auditor','analytics_service','partner_verifier','opportunity_publisher','senior_coordinator','sla_service'));
INSERT INTO authz.roles(code,description) VALUES
 ('senior_coordinator','Additional permission for a coordinator to reopen cases'),
 ('sla_service','Tenant deadline worker');
ALTER TABLE public.support_cases
 DROP CONSTRAINT support_cases_status_check,
 ADD CONSTRAINT support_cases_status_check CHECK(status IN ('open','review','assigned','in_progress','waiting','resolved','closed')),
 ADD COLUMN request_key text CHECK(length(request_key) BETWEEN 1 AND 128),
 ADD COLUMN request_hash bytea,
 ADD COLUMN priority text NOT NULL DEFAULT 'P3' CHECK(priority IN ('P1','P2','P3','P4')),
 ADD COLUMN due_at timestamptz NOT NULL DEFAULT (now()+interval '3 days'),
 ADD COLUMN follow_up_at timestamptz,
 ADD COLUMN outcome text CHECK(outcome IN ('achieved','partial','not_achieved')),
 ADD COLUMN result_note text CHECK(length(result_note) BETWEEN 1 AND 1000),
 ADD COLUMN reason text NOT NULL DEFAULT 'created' CHECK(length(reason) BETWEEN 1 AND 80),
 ADD COLUMN needs_alternative boolean NOT NULL DEFAULT false,
 ADD COLUMN preferred_contact text NOT NULL DEFAULT 'IN_APP' CHECK(preferred_contact='IN_APP');
CREATE UNIQUE INDEX support_case_request_key ON public.support_cases(tenant_id,created_by,request_key);
CREATE INDEX support_case_due ON public.support_cases(tenant_id,due_at) WHERE status NOT IN ('closed','resolved');
GRANT INSERT(request_key,request_hash,preferred_contact) ON public.support_cases TO hart_runtime;
GRANT UPDATE(priority,follow_up_at,outcome,result_note,reason,needs_alternative) ON public.support_cases TO hart_runtime;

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
  IF NOT coordinator_request OR OLD.status NOT IN ('review','assigned','in_progress','waiting')
      OR NEW.status <> 'assigned' THEN
   RAISE EXCEPTION 'invalid assignment' USING ERRCODE='42501';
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
  IF NEW.priority IS DISTINCT FROM OLD.priority AND NOT (coordinator_request AND OLD.status='open' AND NEW.status='review') THEN
   RAISE EXCEPTION 'invalid priority change' USING ERRCODE='42501';
  END IF;
  IF OLD.status='open' AND NEW.status='review' THEN
   NEW.due_at=now()+CASE NEW.priority WHEN 'P1' THEN interval '0 minutes' WHEN 'P2' THEN interval '1 day' WHEN 'P3' THEN interval '3 days' ELSE interval '7 days' END;
  END IF;
  IF OLD.status='closed' AND NEW.status='in_progress' THEN
   NEW.due_at=now()+interval '1 day';
  END IF;
  next_status_valid :=
    (coordinator_request AND OLD.status='open' AND NEW.status='review')
    OR (owner_request AND authz.has_role('veteran') AND OLD.status='resolved' AND NEW.status IN ('closed','in_progress'))
    OR (coordinator_request AND OLD.status='resolved' AND NEW.status='in_progress')
    OR (coordinator_request AND authz.has_role('senior_coordinator') AND OLD.status='closed'
        AND NEW.status='in_progress' AND NEW.reason='appeal' AND now()<=OLD.updated_at+interval '30 days');
  IF NOT next_status_valid THEN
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
   next_status_valid := ((assigned_staff_request AND OLD.assigned_to=authz.current_subject()) OR coordinator_request) AND (
    (OLD.status='assigned' AND NEW.status='in_progress' AND OLD.assigned_to=authz.current_subject())
    OR (OLD.status='in_progress' AND NEW.status IN ('waiting','resolved'))
    OR (OLD.status='waiting' AND NEW.status='in_progress')
   );
  END IF;
  IF next_status_valid IS NOT TRUE THEN
   RAISE EXCEPTION 'case status transition is not permitted for this actor' USING ERRCODE='42501';
  END IF;
 ELSE
  RAISE EXCEPTION 'unknown case operation action' USING ERRCODE='42501';
 END IF;
 IF NEW.status='closed' AND (OLD.outcome IS NULL OR NEW.outcome IS DISTINCT FROM OLD.outcome OR NEW.result_note IS DISTINCT FROM OLD.result_note) THEN
  RAISE EXCEPTION 'closure requires prior outcome' USING ERRCODE='23514';
 END IF;
 IF NEW.status IN ('closed','resolved') AND (NEW.outcome IS NULL OR nullif(btrim(NEW.result_note),'') IS NULL OR NEW.needs_alternative) THEN
  RAISE EXCEPTION 'missing outcome or pending task' USING ERRCODE='23514';
 END IF;
 IF NEW.status NOT IN ('closed','resolved') THEN NEW.outcome=NULL; NEW.result_note=NULL; END IF;
 IF NEW.status='waiting' AND (NEW.follow_up_at IS NULL OR NEW.follow_up_at<=now()) THEN
  RAISE EXCEPTION 'waiting requires a follow-up time' USING ERRCODE='23514';
 END IF;
 IF NEW.status<>'waiting' THEN NEW.follow_up_at=NULL; END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;

DROP TRIGGER support_case_transition_guard ON public.support_cases;
CREATE TRIGGER support_case_transition_guard BEFORE UPDATE ON public.support_cases
FOR EACH ROW EXECUTE FUNCTION public.enforce_support_case_transition();

CREATE TABLE public.case_events(
 seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 case_id uuid NOT NULL REFERENCES public.support_cases(id),
 tenant_id uuid NOT NULL, actor_id uuid NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 previous_status text, status text NOT NULL, reason text NOT NULL,
 deadline timestamptz, request_id text NOT NULL
);
CREATE INDEX case_events_history ON public.case_events(tenant_id,case_id,seq);
CREATE UNIQUE INDEX case_events_alert ON public.case_events(case_id,deadline,reason) WHERE deadline IS NOT NULL;
ALTER TABLE public.case_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.case_events FORCE ROW LEVEL SECURITY;
GRANT INSERT,SELECT ON public.case_events TO hart_runtime;
CREATE POLICY visible_case_events ON public.case_events FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND authz.current_purpose()='case_management'
 AND EXISTS(SELECT FROM public.support_cases c WHERE c.id=case_id AND c.tenant_id=authz.current_tenant_id()));
CREATE POLICY case_event_append ON public.case_events FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id() AND actor_id=authz.current_user_id()
 AND pg_trigger_depth()>0 AND authz.current_purpose()='case_management');
CREATE FUNCTION public.record_case_change() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.case_events(case_id,tenant_id,actor_id,previous_status,status,reason,request_id)
 VALUES(NEW.id,NEW.tenant_id,authz.current_user_id(),OLD.status,NEW.status,NEW.reason,authz.current_request_id());
 RETURN NEW;
END $$;
CREATE TRIGGER case_change AFTER INSERT OR UPDATE ON public.support_cases FOR EACH ROW EXECUTE FUNCTION public.record_case_change();
COMMIT;
