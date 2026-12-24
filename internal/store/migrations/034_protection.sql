BEGIN;
-- Retain the original limits on legacy fixtures. The API validates the
-- Unicode length before encryption. The extra space is bounded for UTF-8.
ALTER TABLE public.support_cases
 DROP CONSTRAINT support_cases_title_check,
 DROP CONSTRAINT support_cases_description_check,
 DROP CONSTRAINT support_cases_result_note_check,
 ADD CHECK(length(title) BETWEEN 3 AND 180 OR (title LIKE 'hart:1:%' AND length(title)<=1100)),
 ADD CHECK(length(description)<=5000 OR (description LIKE 'hart:1:%' AND length(description)<=27000)),
 ADD CHECK(length(result_note) BETWEEN 1 AND 1000 OR (result_note LIKE 'hart:1:%' AND length(result_note)<=5500));
REVOKE INSERT,UPDATE ON veteran.profiles FROM hart_runtime;
GRANT INSERT(user_id,tenant_id,display_name,preferred_language), UPDATE(display_name,preferred_language) ON veteran.profiles TO hart_runtime;
DROP POLICY veteran_scope ON veteran.profiles;
CREATE POLICY profile_self ON veteran.profiles USING (
 tenant_id=authz.current_tenant_id() AND user_id=authz.current_user_id())
 WITH CHECK(tenant_id=authz.current_tenant_id() AND user_id=authz.current_user_id()
 AND authz.current_purpose()='self_access' AND authz.has_role('veteran'));
CREATE POLICY profile_link ON veteran.profiles FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND authz.current_purpose()='case_management'
 AND authz.current_action()='assign_case' AND authz.current_step_up()
 AND (authz.has_role('senior_coordinator') OR authz.has_role('coordinator')));

-- Control plane. No runtime access to raw decisions, counters or challenges.
CREATE TABLE authz.release_log(
 seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant uuid NOT NULL, release_id uuid NOT NULL,
 decision text NOT NULL CHECK(decision IN ('owner','security','stop')),
 signer name NOT NULL DEFAULT session_user,
 recorded timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(tenant,release_id,decision)
);
REVOKE ALL ON authz.release_log FROM PUBLIC,hart_runtime,hart_analytics;
-- Grant INSERT only on named columns of these views to separate personal logins.
-- View predicates and defaults pin the duty, time and original database login.
CREATE VIEW authz.owner_signoff AS SELECT tenant,release_id,decision FROM authz.release_log WHERE decision='owner' WITH CASCADED CHECK OPTION;
CREATE VIEW authz.security_signoff AS SELECT tenant,release_id,decision FROM authz.release_log WHERE decision='security' WITH CASCADED CHECK OPTION;
CREATE VIEW authz.incident_stop AS SELECT tenant,release_id,decision FROM authz.release_log WHERE decision='stop' WITH CASCADED CHECK OPTION;
REVOKE ALL ON authz.owner_signoff,authz.security_signoff,authz.incident_stop FROM PUBLIC,hart_runtime,hart_analytics;

CREATE FUNCTION authz.live_allowed(target uuid, release text) RETURNS boolean
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF release='' THEN RETURN NOT EXISTS(SELECT FROM authz.release_log); END IF;
 RETURN (SELECT count(DISTINCT signer)=2 AND count(*)=2 AND bool_and(decision<>'stop')
 AND min(recorded)>statement_timestamp()-interval '30 days' AND max(recorded)<=statement_timestamp()
 FROM authz.release_log WHERE tenant=target AND release_id=release::uuid);
END $$;
REVOKE ALL ON FUNCTION authz.live_allowed(uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION authz.live_allowed(uuid,text) TO hart_runtime,hart_analytics;

CREATE FUNCTION authz.runtime_safe() RETURNS boolean LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT current_user='hart_runtime' AND session_user=current_user
 AND EXISTS(SELECT FROM pg_roles WHERE rolname=current_user AND NOT(rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication))
 AND NOT EXISTS(SELECT FROM pg_auth_members WHERE member=current_user::regrole)
 AND NOT has_schema_privilege('authz','CREATE') AND NOT has_schema_privilege('public','CREATE')
 AND NOT has_table_privilege('public.audit_events','SELECT,UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('authz.identities','UPDATE,INSERT')
 AND NOT has_any_column_privilege('authz.user_roles','UPDATE,INSERT')
 AND NOT has_table_privilege('authz.identities','DELETE,TRUNCATE')
 AND NOT has_table_privilege('authz.user_roles','DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('clinical.records','SELECT,INSERT,UPDATE')
 AND NOT has_any_column_privilege('psychological.records','SELECT,INSERT,UPDATE')
 AND NOT has_any_column_privilege('authz.release_log','SELECT,INSERT,UPDATE')
 AND NOT has_any_column_privilege('authz.owner_signoff','INSERT')
 AND NOT has_any_column_privilege('authz.security_signoff','INSERT')
 AND NOT EXISTS (
 SELECT FROM unnest(ARRAY['public.support_cases','public.case_events','public.audit_events',
 'public.case_documents','veteran.profiles','recovery.plans','legal.matters','social.applications',
 'clinical.records','psychological.records','clinical.visits','psychological.visits',
 'authz.phones','authz.push_jobs','authz.registrations','authz.verification_events','authz.operator_alerts',
 'authz.care_routes','authz.case_assignments','authz.veteran_assignments','partners.referrals',
 'employment.applications','analytics.tenant_aggregate_metrics']) AS required(tbl)
 LEFT JOIN pg_class c ON c.oid=to_regclass(required.tbl)
 WHERE c.oid IS NULL OR NOT c.relrowsecurity OR NOT c.relforcerowsecurity OR c.relowner=current_user::regrole)
$$;
REVOKE ALL ON FUNCTION authz.runtime_safe() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION authz.runtime_safe() TO hart_runtime;

CREATE TABLE authz.request_budget(
 tenant uuid NOT NULL, actor bytea NOT NULL, operation text NOT NULL CHECK(operation IN ('general','review','bind','unbind')),
 started timestamptz NOT NULL, hits integer NOT NULL,
 PRIMARY KEY(tenant,actor,operation)
);
REVOKE ALL ON authz.request_budget FROM PUBLIC,hart_runtime,hart_analytics;
CREATE INDEX budget_age ON authz.request_budget(started);
CREATE FUNCTION authz.reserve_budget(target uuid, actor_sub text, bucket text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n integer; cap integer:=CASE WHEN bucket='general' THEN 120 ELSE 10 END;
BEGIN
 IF length(actor_sub) NOT BETWEEN 1 AND 512 THEN RETURN false; END IF;
 INSERT INTO authz.request_budget AS q VALUES(target,sha256(convert_to(actor_sub,'UTF8')),bucket,statement_timestamp(),1)
 ON CONFLICT(tenant,actor,operation) DO UPDATE SET
 hits=CASE WHEN q.started<=excluded.started-interval '60 seconds' THEN 1 ELSE least(q.hits+1,cap+1) END,
 started=CASE WHEN q.started<=excluded.started-interval '60 seconds' THEN excluded.started ELSE q.started END
 RETURNING hits INTO n;
 IF random()<0.01 THEN
  DELETE FROM authz.request_budget WHERE ctid IN
  (SELECT ctid FROM authz.request_budget WHERE started<now()-interval '1 day' LIMIT 200 FOR UPDATE SKIP LOCKED);
 END IF;
 RETURN n<=cap;
END $$;
REVOKE ALL ON FUNCTION authz.reserve_budget(uuid,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION authz.reserve_budget(uuid,text,text) TO hart_runtime;

-- A new code may be issued after expiry without creating a review event.
ALTER TABLE authz.registrations ALTER COLUMN challenge SET DEFAULT 'unused';
CREATE TABLE authz.short_proofs(
 target_id uuid PRIMARY KEY REFERENCES authz.registrations(id),
 code text NOT NULL, expires timestamptz NOT NULL
);
REVOKE ALL ON authz.short_proofs FROM PUBLIC,hart_runtime,hart_analytics;
CREATE OR REPLACE FUNCTION authz.my_challenge(target uuid) RETURNS text
 LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE result text;
BEGIN
 IF authz.is_applicant() IS NOT TRUE THEN RETURN NULL; END IF;
 PERFORM FROM authz.registrations WHERE id=target AND tenant_id=authz.current_tenant_id()
 AND subject=authz.current_subject() AND status='pending';
 IF NOT FOUND THEN RETURN NULL; END IF;
 INSERT INTO authz.short_proofs AS p VALUES(target,left(replace(gen_random_uuid()::text,'-',''),12),clock_timestamp()+interval '10 minutes')
 ON CONFLICT(target_id) DO UPDATE SET code=excluded.code,expires=excluded.expires WHERE p.expires<=clock_timestamp();
 SELECT code INTO result FROM authz.short_proofs WHERE target_id=target;
 RETURN result;
END $$;
CREATE OR REPLACE FUNCTION authz.decide_registration(target uuid,decision text,explanation text,proof text)
 RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF authz.is_reviewer() IS NOT TRUE OR decision NOT IN ('approved','declined') THEN RETURN false; END IF;
 IF decision='approved' THEN
  PERFORM FROM authz.short_proofs WHERE target_id=target AND code=proof AND expires>clock_timestamp() FOR UPDATE;
  IF NOT FOUND THEN RETURN false; END IF;
 END IF;
 UPDATE authz.registrations SET status=decision,reason=explanation,challenge=NULL,
    reviewed_at=now(),reviewer=authz.current_user_id()
 WHERE id=target AND status='pending' AND tenant_id=authz.current_tenant_id() AND subject<>authz.current_subject()
 AND (decision='declined' OR EXISTS(SELECT FROM authz.short_proofs WHERE target_id=target AND code=proof AND expires>clock_timestamp()));
 IF NOT FOUND THEN RETURN false; END IF;
 DELETE FROM authz.short_proofs WHERE target_id=target;
 RETURN true;
END $$;
COMMIT;
