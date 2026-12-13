BEGIN;

-- Runtime role is intentionally not a superuser, table owner, or BYPASSRLS role.
-- Create it through database provisioning before applying this migration.
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='hart_runtime') THEN
  RAISE EXCEPTION 'hart_runtime role must be provisioned before migration 006';
 END IF;
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='hart_runtime' AND (rolsuper OR rolbypassrls)) THEN
  RAISE EXCEPTION 'hart_runtime must not have SUPERUSER or BYPASSRLS';
 END IF;
END $$;

-- CONNECT on the database is provisioned by the database operator outside this migration.
GRANT USAGE ON SCHEMA public,authz TO hart_runtime;

GRANT INSERT ON TABLE public.hart_users TO hart_runtime;
GRANT SELECT,INSERT ON TABLE public.support_cases TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE veteran.profiles TO hart_runtime;
GRANT INSERT ON TABLE public.audit_events TO hart_runtime;
GRANT SELECT ON TABLE authz.identities,authz.user_roles,authz.roles,authz.case_assignments TO hart_runtime;
GRANT USAGE,SELECT ON SEQUENCE public.audit_events_id_seq TO hart_runtime;

GRANT EXECUTE ON FUNCTION authz.current_user_id() TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.current_tenant_id() TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.current_purpose() TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.current_request_id() TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.current_step_up() TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.has_role(text) TO hart_runtime;
GRANT EXECUTE ON FUNCTION authz.has_veteran_assignment(uuid,text) TO hart_runtime;

COMMIT;
