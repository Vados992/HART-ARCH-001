BEGIN;
CREATE TABLE public.case_documents (
 id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 case_id uuid NOT NULL REFERENCES public.support_cases(id),
 owner_id uuid NOT NULL,
 media_type text NOT NULL CHECK(media_type IN ('application/pdf','image/jpeg','image/png')),
 created_at timestamptz NOT NULL DEFAULT now(),
 size_bytes integer NOT NULL CHECK(size_bytes BETWEEN 1 AND 5242880),
 key_id text NOT NULL,
 ciphertext bytea NOT NULL CHECK(octet_length(ciphertext)=size_bytes+28)
);
CREATE INDEX documents_per_case ON public.case_documents(tenant_id,case_id,created_at DESC);
ALTER TABLE public.case_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.case_documents FORCE ROW LEVEL SECURITY;
GRANT SELECT,INSERT ON public.case_documents TO hart_runtime;
CREATE POLICY attach_own_document ON public.case_documents FOR INSERT TO hart_runtime WITH CHECK (
 authz.current_step_up() AND authz.current_purpose()='case_management'
 AND tenant_id=authz.current_tenant_id() AND owner_id=authz.current_user_id()
 AND authz.has_role('veteran') AND EXISTS (
 SELECT FROM public.support_cases c WHERE c.id=case_id AND c.tenant_id=authz.current_tenant_id()
 AND c.created_by=authz.current_subject() AND c.status NOT IN ('closed','resolved')));
CREATE POLICY read_case_document ON public.case_documents FOR SELECT TO hart_runtime USING (
 authz.current_step_up() AND authz.current_purpose()='case_management'
 AND tenant_id=authz.current_tenant_id() AND EXISTS (
 SELECT FROM public.support_cases c WHERE c.id=case_id AND c.tenant_id=authz.current_tenant_id()
 AND ((owner_id=authz.current_user_id() AND c.created_by=authz.current_subject() AND authz.has_role('veteran'))
 OR (c.status NOT IN ('resolved','closed') AND c.assigned_to=authz.current_subject()
 AND authz.has_role('coordinator') AND EXISTS (
 SELECT FROM authz.case_assignments ca WHERE ca.case_id=c.id AND ca.tenant_id=c.tenant_id
 AND ca.user_id=authz.current_user_id() AND ca.relationship='case_management' AND ca.active)))));
COMMIT;
