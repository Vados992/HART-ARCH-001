BEGIN;
-- Explicitly bind the verified external subject, account, organisation and role.
CREATE FUNCTION authz.care_actor(duty text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT authz.current_step_up() AND authz.current_action()='care_visit'
 AND EXISTS(SELECT FROM authz.identities i JOIN authz.user_roles u USING(user_id,tenant_id)
 JOIN authz.roles r ON r.id=u.role_id
 WHERE i.active AND i.subject=authz.current_subject() AND i.user_id=authz.current_user_id()
 AND i.tenant_id=authz.current_tenant_id() AND r.code=duty)
$$;

-- Staff routing is provisioned separately. No ordinary application identity
-- can grant itself a medical relationship via the generic assignment tables.
CREATE TABLE authz.care_routes(
 tenant_id uuid NOT NULL, veteran_id uuid NOT NULL REFERENCES veteran.profiles(id),
 purpose text NOT NULL CHECK(purpose IN ('care_delivery','psychological_support')),
 specialist uuid NOT NULL REFERENCES authz.identities(user_id),
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,veteran_id,purpose)
);
ALTER TABLE authz.care_routes ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.care_routes FORCE ROW LEVEL SECURITY;
CREATE POLICY route_provision ON authz.care_routes FOR ALL USING (
 current_user=(SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid='authz.care_routes'::regclass)
 AND tenant_id=authz.current_tenant_id());
CREATE POLICY route_visibility ON authz.care_routes FOR SELECT TO hart_runtime USING (
 tenant_id=authz.current_tenant_id() AND expires_at>now() AND (
  (authz.current_purpose()='self_access' AND authz.care_actor('veteran')
   AND EXISTS(SELECT FROM veteran.profiles p WHERE p.id=veteran_id AND p.tenant_id=authz.current_tenant_id() AND p.user_id=authz.current_user_id()))
  OR (authz.current_purpose()=purpose AND specialist=authz.current_user_id()
   AND authz.care_actor(CASE purpose WHEN 'care_delivery' THEN 'clinician' ELSE 'psychologist' END))));
GRANT SELECT ON authz.care_routes TO hart_runtime;

CREATE FUNCTION authz.valid_route(profile_id uuid, staff_id uuid, service text)
 RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT FROM authz.care_routes a
 JOIN authz.identities i ON i.user_id=a.specialist AND i.tenant_id=a.tenant_id
 JOIN authz.user_roles u USING(user_id)
 JOIN authz.roles r ON r.id=u.role_id
 WHERE a.tenant_id=authz.current_tenant_id() AND u.tenant_id=a.tenant_id AND a.veteran_id=profile_id
 AND a.specialist=staff_id AND a.purpose=service AND a.expires_at>now() AND i.active
 AND r.code=CASE service WHEN 'care_delivery' THEN 'clinician' ELSE 'psychologist' END)
$$;

CREATE FUNCTION authz.check_visit() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.starts_at<=now() OR NEW.starts_at>now()+interval '90 days'
   OR NEW.starts_at<>date_trunc('hour',NEW.starts_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
  THEN RAISE EXCEPTION 'invalid slot' USING ERRCODE='23514'; END IF;
 ELSE
  IF NOT (
   (authz.current_purpose()='self_access' AND OLD.status IN ('requested','confirmed') AND NEW.status='withdrawn')
   OR (authz.current_purpose()=TG_ARGV[0] AND OLD.status='requested'
       AND (NEW.status='declined' OR (NEW.status='confirmed' AND OLD.starts_at>now())))
   OR (authz.current_purpose()=TG_ARGV[0] AND OLD.status='confirmed'
       AND (NEW.status='cancelled' OR (NEW.status='completed' AND OLD.starts_at<=now())))
  ) THEN RAISE EXCEPTION 'invalid transition' USING ERRCODE='23514'; END IF;
  NEW.updated_at=clock_timestamp();
 END IF;
 RETURN NEW;
END $$;

DO $$
DECLARE zone text; duty text; service text;
BEGIN
 FOR zone,duty,service IN VALUES ('clinical','clinician','care_delivery'),('psychological','psychologist','psychological_support') LOOP
  EXECUTE format($ddl$
    CREATE TABLE %1$I.visits(
      id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
      tenant_id uuid NOT NULL DEFAULT authz.current_tenant_id(),
      veteran_id uuid NOT NULL REFERENCES veteran.profiles(id),
      owner_id uuid NOT NULL DEFAULT authz.current_user_id(),
      specialist uuid NOT NULL REFERENCES authz.identities(user_id),
      format text NOT NULL CHECK(format IN ('remote','onsite')),
      consent text NOT NULL CHECK(consent='visit-v1'),
      consented_at timestamptz NOT NULL DEFAULT now(),
      starts_at timestamptz NOT NULL,
      status text NOT NULL DEFAULT 'requested' CHECK(status IN ('requested','confirmed','withdrawn','completed','declined','cancelled')),
      updated_at timestamptz NOT NULL DEFAULT now()
    );
    CREATE UNIQUE INDEX one_active_visit ON %1$I.visits(tenant_id,veteran_id) WHERE status IN ('requested','confirmed');
    CREATE UNIQUE INDEX confirmed_slot ON %1$I.visits(tenant_id,specialist,starts_at) WHERE status='confirmed';
    CREATE INDEX visit_queue ON %1$I.visits(tenant_id,specialist,starts_at);
    ALTER TABLE %1$I.visits ENABLE ROW LEVEL SECURITY;
    ALTER TABLE %1$I.visits FORCE ROW LEVEL SECURITY;
    CREATE POLICY own_visits ON %1$I.visits FOR SELECT USING (
      tenant_id=authz.current_tenant_id() AND authz.current_purpose()='self_access' AND authz.care_actor('veteran')
      AND EXISTS(SELECT FROM veteran.profiles p WHERE p.id=veteran_id AND p.user_id=authz.current_user_id() AND p.tenant_id=authz.current_tenant_id()));
    CREATE POLICY request_visit ON %1$I.visits FOR INSERT WITH CHECK (
      tenant_id=authz.current_tenant_id() AND authz.current_purpose()='self_access' AND authz.care_actor('veteran')
      AND authz.valid_route(veteran_id,specialist,%2$L) AND specialist<>authz.current_user_id() AND status='requested');
    CREATE POLICY withdraw_visit ON %1$I.visits FOR UPDATE USING (
      tenant_id=authz.current_tenant_id() AND authz.current_purpose()='self_access' AND authz.care_actor('veteran')
      AND EXISTS(SELECT FROM veteran.profiles p WHERE p.id=veteran_id AND p.user_id=authz.current_user_id() AND p.tenant_id=authz.current_tenant_id()))
      WITH CHECK(status='withdrawn');
    CREATE POLICY assigned_visits ON %1$I.visits FOR SELECT USING (
      tenant_id=authz.current_tenant_id() AND authz.current_purpose()=%2$L AND authz.care_actor(%3$L)
      AND specialist=authz.current_user_id() AND status<>'withdrawn' AND authz.valid_route(veteran_id,specialist,%2$L));
    CREATE POLICY decide_visit ON %1$I.visits FOR UPDATE USING (
      tenant_id=authz.current_tenant_id() AND authz.current_purpose()=%2$L AND authz.care_actor(%3$L)
      AND specialist=authz.current_user_id() AND authz.valid_route(veteran_id,specialist,%2$L))
      WITH CHECK(status IN ('confirmed','completed','declined','cancelled'));
    CREATE TRIGGER visit_transition BEFORE INSERT OR UPDATE ON %1$I.visits
      FOR EACH ROW EXECUTE FUNCTION authz.check_visit(%2$L);
    GRANT USAGE ON SCHEMA %1$I TO hart_runtime;
    REVOKE ALL ON %1$I.records FROM hart_runtime;
    GRANT SELECT,INSERT(veteran_id,specialist,format,consent,starts_at),UPDATE(status) ON %1$I.visits TO hart_runtime;
  $ddl$,zone,service,duty);
 END LOOP;
END $$;
COMMIT;
