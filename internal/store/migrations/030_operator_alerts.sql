BEGIN;
-- This outbox contains no identity or verification data. Never send its foreign key.
CREATE TABLE authz.operator_alerts (
 event_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 registration_id uuid NOT NULL UNIQUE REFERENCES authz.registrations(id),
 tenant_id uuid NOT NULL,
 available_at timestamptz NOT NULL,
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 6),
 delivered_at timestamptz
);
CREATE INDEX alerts_due ON authz.operator_alerts(tenant_id,available_at)
 WHERE delivered_at IS NULL AND attempts<6;
ALTER TABLE authz.operator_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE authz.operator_alerts FORCE ROW LEVEL SECURITY;
CREATE POLICY alert_read ON authz.operator_alerts FOR SELECT USING (
 tenant_id=authz.current_tenant_id() AND (authz.deadline_worker() OR authz.is_reviewer()));
CREATE POLICY alert_update ON authz.operator_alerts FOR UPDATE USING (
 tenant_id=authz.current_tenant_id() AND authz.deadline_worker());
CREATE POLICY alert_insert ON authz.operator_alerts FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id() AND authz.is_applicant());
CREATE POLICY alert_cancel ON authz.operator_alerts FOR DELETE USING (
 tenant_id=authz.current_tenant_id() AND authz.is_reviewer());
GRANT SELECT,UPDATE(available_at,attempts,delivered_at) ON authz.operator_alerts TO hart_runtime;

CREATE FUNCTION authz.schedule_registration_alert() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO authz.operator_alerts(registration_id,tenant_id,available_at)
   VALUES(NEW.id,NEW.tenant_id,NEW.submitted_at+interval '24 hours');
 ELSE
  DELETE FROM authz.operator_alerts WHERE registration_id=OLD.id AND tenant_id=OLD.tenant_id;
 END IF;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION authz.schedule_registration_alert() FROM PUBLIC;
CREATE TRIGGER schedule_registration_alert AFTER INSERT OR UPDATE ON authz.registrations
 FOR EACH ROW EXECUTE FUNCTION authz.schedule_registration_alert();
COMMIT;
