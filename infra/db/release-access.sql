-- Run with psql -X as the migration owner in a dedicated database.
-- Inputs are three existing personal LOGIN role names, never passwords.
\set ON_ERROR_STOP on
BEGIN;
SELECT set_config('hart.owner_login', :'owner_login', true),
       set_config('hart.security_login', :'security_login', true),
       set_config('hart.incident_login', :'incident_login', true);
DO $$
BEGIN
 IF (SELECT count(*) FROM pg_roles WHERE rolname IN
  (current_setting('hart.owner_login'),current_setting('hart.security_login'),current_setting('hart.incident_login'))
  AND rolname NOT IN (session_user,'hart_runtime','hart_analytics')
  AND rolcanlogin AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication)
  AND NOT EXISTS(SELECT FROM pg_auth_members m WHERE m.member=pg_roles.oid))<>3 THEN
   RAISE EXCEPTION 'Three separate limited logins required';
 END IF;
END $$;
GRANT USAGE ON SCHEMA authz TO :"owner_login", :"security_login", :"incident_login";
GRANT INSERT(tenant,release_id,decision) ON authz.owner_signoff TO :"owner_login";
GRANT INSERT(tenant,release_id,decision) ON authz.security_signoff TO :"security_login";
GRANT INSERT(tenant,release_id,decision) ON authz.incident_stop TO :"incident_login";
COMMIT;
