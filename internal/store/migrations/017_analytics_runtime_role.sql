BEGIN;

REVOKE INSERT,UPDATE,DELETE,TRUNCATE ON TABLE analytics.tenant_aggregate_metrics FROM hart_runtime;
GRANT SELECT ON TABLE analytics.tenant_aggregate_metrics TO hart_runtime;

DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='hart_analytics') THEN
  RAISE EXCEPTION 'hart_analytics role must be provisioned before migration 017';
 END IF;
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='hart_analytics' AND (rolsuper OR rolbypassrls)) THEN
  RAISE EXCEPTION 'hart_analytics must not have SUPERUSER or BYPASSRLS';
 END IF;
END $$;

GRANT USAGE ON SCHEMA public,authz,analytics TO hart_analytics;
GRANT SELECT ON TABLE authz.identities,authz.user_roles,authz.roles TO hart_analytics;
GRANT SELECT ON TABLE public.support_cases TO hart_analytics;
GRANT SELECT,INSERT,UPDATE,DELETE ON TABLE analytics.tenant_aggregate_metrics TO hart_analytics;
GRANT INSERT ON TABLE public.audit_events TO hart_analytics;
GRANT USAGE,SELECT ON SEQUENCE public.audit_events_id_seq TO hart_analytics;

GRANT EXECUTE ON FUNCTION authz.current_user_id() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.current_tenant_id() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.current_purpose() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.current_request_id() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.current_step_up() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.current_subject() TO hart_analytics;
GRANT EXECUTE ON FUNCTION authz.has_role(text) TO hart_analytics;

COMMIT;
