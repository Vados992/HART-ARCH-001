BEGIN;
CREATE FUNCTION authz.deadline_worker() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT authz.current_purpose()='case_management' AND authz.current_action()='check_deadlines'
 AND authz.has_role('sla_service') AND EXISTS (
  SELECT FROM authz.identities i WHERE i.subject=authz.current_subject()
    AND i.user_id=authz.current_user_id() AND i.tenant_id=authz.current_tenant_id() AND i.active)
$$;
CREATE POLICY support_cases_deadlines ON public.support_cases FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND authz.deadline_worker());
CREATE POLICY deadline_event_append ON public.case_events FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id() AND actor_id=authz.current_user_id() AND authz.deadline_worker()
 AND reason IN ('E0','E1','E2','E3') AND deadline IS NOT NULL AND EXISTS (
  SELECT FROM public.support_cases c WHERE c.id=case_id AND c.tenant_id=authz.current_tenant_id()
    AND c.status=case_events.status AND c.status NOT IN ('closed','resolved')
    AND least(c.follow_up_at,c.due_at)=deadline));
CREATE INDEX case_events_inbox ON public.case_events(tenant_id,seq DESC);
-- Revoke access to the former handler immediately after a case closes.
DROP POLICY support_cases_owner_assignee_read ON public.support_cases;
CREATE POLICY support_cases_owner_assignee_read ON public.support_cases FOR SELECT TO hart_runtime USING (
 tenant_id=authz.current_tenant_id() AND (
  (created_by=authz.current_subject() AND authz.has_role('veteran')) OR
  (status<>'closed' AND assigned_to=authz.current_subject() AND authz.current_purpose()='case_management'
   AND EXISTS(SELECT FROM authz.case_assignments ca WHERE ca.case_id=support_cases.id AND ca.active
    AND ca.user_id=authz.current_user_id() AND ca.tenant_id=authz.current_tenant_id()
    AND ((ca.relationship='social_support' AND authz.has_role('social_worker'))
     OR (ca.relationship='legal_assistance' AND authz.has_role('legal_advisor'))
     OR (ca.relationship='employment_support' AND authz.has_role('employer_partner'))
     OR (ca.relationship='case_management' AND authz.has_role('coordinator')))))));
ALTER POLICY support_cases_coordinator_queue_read ON public.support_cases USING (
 tenant_id=authz.current_tenant_id() AND authz.current_purpose()='case_management'
 AND (authz.has_role('coordinator') OR authz.has_role('admin')));
COMMIT;
