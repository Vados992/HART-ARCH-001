BEGIN;
ALTER TABLE authz.roles DROP CONSTRAINT roles_code_check;
ALTER TABLE authz.roles ADD CONSTRAINT roles_code_check CHECK (code IN
 ('veteran','coordinator','clinician','psychologist','social_worker','legal_advisor','employer_partner','admin','auditor','analytics_service','partner_verifier','opportunity_publisher','senior_coordinator','sla_service','registration_operator'));
INSERT INTO authz.roles(code,description) VALUES ('registration_operator','Manual enrolment review without case access');

-- Each appeal has a new identifier and challenge. An old review cannot decide a new attempt.
CREATE TABLE authz.registrations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 tenant_id uuid NOT NULL DEFAULT authz.current_tenant_id(),
 subject text NOT NULL DEFAULT authz.current_subject(),
 attempt integer NOT NULL CHECK(attempt>0),
 submitted_at timestamptz NOT NULL DEFAULT now(),
 challenge text DEFAULT left(replace(gen_random_uuid()::text,'-',''),12),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','declined')),
 reason text NOT NULL DEFAULT '' CHECK(reason IN ('','incomplete','mismatch','eligibility_unconfirmed')),
 reviewed_at timestamptz,
 reviewer uuid,
 UNIQUE(tenant_id,subject,attempt),
 CHECK ((status='pending')=(challenge IS NOT NULL)),
 CHECK ((status='pending')=(reviewed_at IS NULL)),
 CHECK ((status='pending')=(reviewer IS NULL)),
 CHECK ((status='declined')=(reason<>''))
);
CREATE INDEX registrations_queue ON authz.registrations(tenant_id,status,submitted_at,id);
ALTER TABLE authz.registrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.registrations FORCE ROW LEVEL SECURITY;

CREATE FUNCTION authz.is_applicant() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT authz.current_step_up() AND authz.current_action()='registration_self'
  AND authz.current_purpose()='self_access' AND NOT EXISTS
    (SELECT FROM authz.identities WHERE subject=authz.current_subject())
$$;
CREATE FUNCTION authz.is_reviewer() RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT authz.current_step_up() AND authz.current_action()='registration_review'
  AND authz.current_purpose()='administration' AND authz.has_role('registration_operator')
  AND EXISTS (SELECT FROM authz.identities i WHERE i.active AND i.subject=authz.current_subject()
    AND i.user_id=authz.current_user_id() AND i.tenant_id=authz.current_tenant_id())
$$;

CREATE POLICY registration_read ON authz.registrations FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND ((authz.is_applicant() AND subject=authz.current_subject())
    OR (authz.is_reviewer() AND subject<>authz.current_subject())));
CREATE POLICY registration_open ON authz.registrations FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id() AND subject=authz.current_subject() AND authz.is_applicant()
 AND status='pending');
CREATE POLICY registration_decide ON authz.registrations FOR UPDATE USING (
 tenant_id=authz.current_tenant_id() AND authz.is_reviewer() AND subject<>authz.current_subject() AND status='pending')
 WITH CHECK (tenant_id=authz.current_tenant_id() AND authz.is_reviewer() AND reviewer=authz.current_user_id()
 AND status IN ('approved','declined'));

CREATE TABLE authz.verification_events (
 registration_id uuid NOT NULL REFERENCES authz.registrations(id),
 tenant_id uuid NOT NULL,
 event text NOT NULL CHECK(event IN ('pending','approved','declined')),
 method text NOT NULL,
 reason text NOT NULL,
 operator_id uuid,
 occurred_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(registration_id,event)
);
ALTER TABLE authz.verification_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.verification_events FORCE ROW LEVEL SECURITY;
CREATE POLICY verification_read ON authz.verification_events FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND authz.is_reviewer());
CREATE POLICY verification_append ON authz.verification_events FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id() AND (authz.is_applicant() OR authz.is_reviewer()));

-- Only the reviewed subject can receive a new UUID and only the veteran role.
-- No grants on identities or role bindings are added to the API login.
CREATE FUNCTION authz.record_verification() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE new_user uuid;
BEGIN
 IF TG_OP='UPDATE' AND (authz.is_reviewer() IS NOT TRUE OR OLD.status<>'pending'
     OR NEW.reviewer IS DISTINCT FROM authz.current_user_id()
     OR OLD.tenant_id IS DISTINCT FROM authz.current_tenant_id()
     OR OLD.subject=authz.current_subject()) THEN
   RAISE EXCEPTION 'Invalid registration review';
 END IF;
 INSERT INTO authz.verification_events(registration_id,tenant_id,event,method,reason,operator_id)
 VALUES(NEW.id,NEW.tenant_id,NEW.status,CASE WHEN TG_OP='INSERT' THEN 'idp_mfa' ELSE 'manual' END,NEW.reason,NEW.reviewer);
 IF TG_OP='UPDATE' AND NEW.status='approved' THEN
   INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES(OLD.subject,gen_random_uuid(),OLD.tenant_id)
    RETURNING user_id INTO new_user;
   INSERT INTO authz.user_roles(user_id,role_id,tenant_id)
     SELECT new_user,id,OLD.tenant_id FROM authz.roles WHERE code='veteran';
   IF NOT FOUND THEN RAISE EXCEPTION 'Veteran role unavailable'; END IF;
 END IF;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION authz.record_verification() FROM PUBLIC;
CREATE TRIGGER record_verification AFTER INSERT OR UPDATE ON authz.registrations
 FOR EACH ROW EXECUTE FUNCTION authz.record_verification();

-- An operator receives the challenge in person during manual verification.
-- It is never included in the queue. Failed/stale matches change no rows.
CREATE FUNCTION authz.decide_registration(target uuid, decision text, explanation text, proof text)
 RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF authz.is_reviewer() IS NOT TRUE OR decision NOT IN ('approved','declined') THEN RETURN false; END IF;
 UPDATE authz.registrations SET status=decision,reason=explanation,challenge=NULL,
    reviewed_at=now(),reviewer=authz.current_user_id()
 WHERE id=target AND status='pending' AND tenant_id=authz.current_tenant_id()
   AND subject<>authz.current_subject() AND (decision='declined' OR challenge=proof);
 RETURN FOUND;
END $$;
REVOKE ALL ON FUNCTION authz.decide_registration(uuid,text,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION authz.decide_registration(uuid,text,text,text) TO hart_runtime;

-- Only an applicant can obtain their own challenge. No general SELECT on this column.
CREATE FUNCTION authz.my_challenge(target uuid) RETURNS text LANGUAGE sql STABLE
 SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT challenge FROM authz.registrations WHERE id=target AND authz.is_applicant()
  AND subject=authz.current_subject() AND tenant_id=authz.current_tenant_id() AND status='pending'
$$;
REVOKE ALL ON FUNCTION authz.my_challenge(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION authz.my_challenge(uuid) TO hart_runtime;
GRANT SELECT(id,tenant_id,subject,attempt,submitted_at,status,reason,reviewed_at), INSERT(attempt)
 ON authz.registrations TO hart_runtime;
COMMIT;
