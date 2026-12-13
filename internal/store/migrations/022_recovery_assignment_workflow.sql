BEGIN;
DROP POLICY IF EXISTS recovery_scope ON recovery.plans;
CREATE POLICY recovery_scope ON recovery.plans
USING (
 tenant_id=authz.current_tenant_id()
 AND (
  (authz.current_purpose()='self_access'
   AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()))
  OR
  (authz.current_purpose()='case_management'
   AND authz.has_role('coordinator')
   AND authz.has_veteran_assignment(veteran_id,'case_management'))
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND (
  (authz.current_purpose()='self_access'
   AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()))
  OR
  (authz.current_purpose()='case_management'
   AND authz.has_role('coordinator')
   AND authz.has_veteran_assignment(veteran_id,'case_management'))
 )
);

CREATE OR REPLACE FUNCTION recovery.enforce_plan_transition() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,recovery,authz,veteran
AS $body$
DECLARE
 is_owner boolean;
BEGIN
 SELECT EXISTS(SELECT 1 FROM veteran.profiles v
               WHERE v.id=OLD.veteran_id AND v.user_id=authz.current_user_id())
 INTO is_owner;
 IF authz.current_purpose()='self_access' AND is_owner THEN
  IF NOT (
   (OLD.status='draft' AND NEW.status IN ('active','cancelled'))
   OR (OLD.status='active' AND NEW.status IN ('paused','completed'))
   OR (OLD.status='paused' AND NEW.status IN ('active','cancelled'))
  ) THEN
   RAISE EXCEPTION 'invalid veteran recovery plan transition' USING ERRCODE='23514';
  END IF;
 ELSIF authz.current_purpose()='case_management'
       AND authz.has_role('coordinator')
       AND authz.has_veteran_assignment(OLD.veteran_id,'case_management') THEN
  IF NOT (
   (OLD.status='draft' AND NEW.status='active')
   OR (OLD.status='active' AND NEW.status IN ('paused','completed'))
   OR (OLD.status='paused' AND NEW.status IN ('active','completed'))
  ) THEN
   RAISE EXCEPTION 'invalid coordinator recovery plan transition' USING ERRCODE='23514';
  END IF;
 ELSE
  RAISE EXCEPTION 'recovery plan transition requires owner or assigned coordinator purpose' USING ERRCODE='42501';
 END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS recovery_plan_status_transition ON recovery.plans;
CREATE TRIGGER recovery_plan_status_transition
BEFORE UPDATE OF status ON recovery.plans
FOR EACH ROW EXECUTE FUNCTION recovery.enforce_plan_transition();

REVOKE INSERT,UPDATE ON TABLE recovery.plans FROM hart_runtime;
GRANT SELECT ON TABLE recovery.plans TO hart_runtime;
GRANT INSERT(veteran_id,tenant_id,status,goals,created_by) ON TABLE recovery.plans TO hart_runtime;
GRANT UPDATE(status) ON TABLE recovery.plans TO hart_runtime;
COMMIT;
