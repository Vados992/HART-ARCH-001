BEGIN;
CREATE TABLE authz.phones(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 tenant_id uuid NOT NULL DEFAULT authz.current_tenant_id(),
 user_id uuid NOT NULL DEFAULT authz.current_user_id() REFERENCES authz.identities(user_id),
 address bytea NOT NULL, fingerprint bytea UNIQUE NOT NULL,
 consented_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,user_id)
);
CREATE TABLE authz.push_jobs(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 tenant_id uuid NOT NULL, phone uuid NOT NULL REFERENCES authz.phones(id) ON DELETE CASCADE,
 alert uuid REFERENCES authz.operator_alerts(event_id) ON DELETE CASCADE,
 due timestamptz NOT NULL DEFAULT now(), attempts int NOT NULL DEFAULT 0,
 ticket text, result text CHECK(result IN ('accepted','failed')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_due ON authz.push_jobs(tenant_id,due) WHERE result IS NULL;
ALTER TABLE authz.phones ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.phones FORCE ROW LEVEL SECURITY;
ALTER TABLE authz.push_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.push_jobs FORCE ROW LEVEL SECURITY;

CREATE FUNCTION authz.phone_owner() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT authz.current_action()='device_binding' AND authz.current_purpose()='self_access'
 AND authz.current_step_up() AND (authz.has_role('veteran') OR authz.has_role('registration_operator')) AND EXISTS(
 SELECT FROM authz.identities WHERE active AND user_id=authz.current_user_id()
 AND subject=authz.current_subject() AND tenant_id=authz.current_tenant_id())
$$;
CREATE POLICY phone_self ON authz.phones FOR ALL TO hart_runtime USING(
 tenant_id=authz.current_tenant_id() AND user_id=authz.current_user_id() AND authz.phone_owner());
CREATE POLICY phone_worker ON authz.phones FOR SELECT USING(
 tenant_id=authz.current_tenant_id() AND (authz.deadline_worker() OR pg_trigger_depth()>0));
CREATE POLICY phone_retire ON authz.phones FOR DELETE USING(
 tenant_id=authz.current_tenant_id() AND authz.deadline_worker());
CREATE POLICY job_worker ON authz.push_jobs FOR ALL USING(
 tenant_id=authz.current_tenant_id() AND authz.deadline_worker());
CREATE POLICY job_enqueue ON authz.push_jobs FOR INSERT WITH CHECK(
 pg_trigger_depth()>0 AND tenant_id=authz.current_tenant_id());
GRANT SELECT,DELETE,INSERT(address,fingerprint) ON authz.phones TO hart_runtime;
GRANT SELECT,UPDATE(due,ticket,attempts,result),DELETE ON authz.push_jobs TO hart_runtime;

-- Only the random phone reference crosses into the queue. No visit kind, content or case ID.
CREATE FUNCTION authz.queue_phone_update() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog AS $$
DECLARE recipient uuid;
BEGIN
 IF TG_TABLE_NAME='case_events' THEN
  SELECT i.user_id INTO recipient FROM public.support_cases c JOIN authz.identities i
  ON i.subject=c.created_by AND i.tenant_id=c.tenant_id
  WHERE c.id=NEW.case_id AND c.tenant_id=NEW.tenant_id AND i.active;
  IF recipient=NEW.actor_id THEN RETURN NULL; END IF;
 ELSE
  recipient=NEW.owner_id;
  IF recipient=authz.current_user_id() THEN RETURN NULL; END IF;
 END IF;
 INSERT INTO authz.push_jobs(tenant_id,phone)
 SELECT tenant_id,id FROM authz.phones WHERE tenant_id=NEW.tenant_id AND user_id=recipient;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION authz.queue_phone_update() FROM PUBLIC;
CREATE POLICY resolve_event_owner ON public.support_cases FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND pg_trigger_depth()>0 AND
 current_user=(SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid='authz.phones'::regclass));
CREATE TRIGGER notify_case AFTER INSERT ON public.case_events FOR EACH ROW EXECUTE FUNCTION authz.queue_phone_update();
CREATE TRIGGER notify_clinical AFTER UPDATE OF status ON clinical.visits FOR EACH ROW EXECUTE FUNCTION authz.queue_phone_update();
CREATE TRIGGER notify_psychological AFTER UPDATE OF status ON psychological.visits FOR EACH ROW EXECUTE FUNCTION authz.queue_phone_update();
CREATE FUNCTION authz.queue_operator_push() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO authz.push_jobs(tenant_id,phone,alert,due,created_at)
 SELECT p.tenant_id,p.id,NEW.event_id,NEW.available_at,NEW.available_at
 FROM authz.phones p JOIN authz.user_roles u USING(user_id,tenant_id)
 JOIN authz.roles r ON r.id=u.role_id AND r.code='registration_operator'
 WHERE p.tenant_id=NEW.tenant_id;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION authz.queue_operator_push() FROM PUBLIC;
CREATE TRIGGER notify_review AFTER INSERT ON authz.operator_alerts FOR EACH ROW EXECUTE FUNCTION authz.queue_operator_push();
COMMIT;
