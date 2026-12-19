BEGIN;
DROP POLICY IF EXISTS social_scope ON social.applications;
CREATE POLICY social_scope ON social.applications
USING (
 tenant_id=authz.current_tenant_id()
 AND (
  (authz.current_purpose()='self_access'
   AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()))
  OR
  (authz.current_purpose()='social_support'
   AND authz.has_role('social_worker')
   AND authz.has_veteran_assignment(veteran_id,'social_support'))
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (
  (authz.current_purpose()='self_access'
   AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()))
  OR
  (authz.current_purpose()='social_support'
   AND authz.has_role('social_worker')
   AND authz.has_veteran_assignment(veteran_id,'social_support'))
 )
);

CREATE OR REPLACE FUNCTION social.enforce_application_transition() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,social,authz,veteran
AS $body$
DECLARE
 is_owner boolean;
BEGIN
 SELECT EXISTS(SELECT 1 FROM veteran.profiles v
               WHERE v.id=OLD.veteran_id AND v.user_id=authz.current_user_id())
 INTO is_owner;
 IF authz.current_purpose()='self_access' AND is_owner THEN
  IF NEW.status<>'withdrawn' OR OLD.status NOT IN ('submitted','under_review','awaiting_information') THEN
   RAISE EXCEPTION 'veteran may only withdraw an active social application' USING ERRCODE='23514';
  END IF;
 ELSIF authz.current_purpose()='social_support'
       AND authz.has_role('social_worker')
       AND authz.has_veteran_assignment(OLD.veteran_id,'social_support') THEN
  IF NOT (
   (OLD.status='submitted' AND NEW.status IN ('under_review','awaiting_information'))
   OR (OLD.status='under_review' AND NEW.status IN ('awaiting_information','approved','rejected'))
   OR (OLD.status='awaiting_information' AND NEW.status IN ('under_review','approved','rejected'))
  ) THEN
   RAISE EXCEPTION 'invalid social worker application transition' USING ERRCODE='23514';
  END IF;
 ELSE
  RAISE EXCEPTION 'social application transition requires owner or assigned social worker purpose' USING ERRCODE='42501';
 END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS social_application_status_transition ON social.applications;
CREATE TRIGGER social_application_status_transition
BEFORE UPDATE OF status ON social.applications
FOR EACH ROW EXECUTE FUNCTION social.enforce_application_transition();

REVOKE INSERT,UPDATE ON TABLE social.applications FROM hart_runtime;
GRANT SELECT ON TABLE social.applications TO hart_runtime;
GRANT INSERT(veteran_id,tenant_id,service_code,payload) ON TABLE social.applications TO hart_runtime;
GRANT UPDATE(status) ON TABLE social.applications TO hart_runtime;
COMMIT;
