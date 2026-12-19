BEGIN;
CREATE TABLE IF NOT EXISTS employment.applications (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 veteran_id uuid NOT NULL REFERENCES veteran.profiles(id),
 tenant_id uuid NOT NULL,
 opportunity_id uuid NOT NULL REFERENCES employment.opportunities(id),
 opportunity_title_snapshot text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'submitted' CHECK(status IN ('submitted','withdrawn')),
 consent_version text NOT NULL CHECK(consent_version='1.0'),
 consented_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE employment.applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE employment.applications FORCE ROW LEVEL SECURITY;
CREATE INDEX IF NOT EXISTS employment_applications_veteran_created_idx
 ON employment.applications(veteran_id,created_at DESC);
CREATE INDEX IF NOT EXISTS employment_applications_opportunity_status_idx
 ON employment.applications(tenant_id,opportunity_id,status,created_at DESC);

CREATE OR REPLACE FUNCTION employment.populate_application_snapshot() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,employment
AS $body$
BEGIN
 SELECT o.title INTO NEW.opportunity_title_snapshot
 FROM employment.opportunities o
 WHERE o.id=NEW.opportunity_id AND o.tenant_id=NEW.tenant_id AND o.active=true;
 IF NOT FOUND THEN
  RAISE EXCEPTION 'active employment opportunity not found' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS employment_application_snapshot_before_insert ON employment.applications;
CREATE TRIGGER employment_application_snapshot_before_insert
BEFORE INSERT ON employment.applications
FOR EACH ROW EXECUTE FUNCTION employment.populate_application_snapshot();

CREATE OR REPLACE FUNCTION employment.enforce_application_withdrawal() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,employment,authz,veteran
AS $body$
DECLARE
 is_owner boolean;
BEGIN
 SELECT EXISTS(SELECT 1 FROM veteran.profiles v
               WHERE v.id=OLD.veteran_id AND v.user_id=authz.current_user_id())
 INTO is_owner;
 IF authz.current_purpose()<>'employment_support' OR NOT is_owner
    OR OLD.status<>'submitted' OR NEW.status<>'withdrawn' THEN
  RAISE EXCEPTION 'only the veteran may withdraw a submitted employment application' USING ERRCODE='42501';
 END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS employment_application_status_transition ON employment.applications;
CREATE TRIGGER employment_application_status_transition
BEFORE UPDATE OF status ON employment.applications
FOR EACH ROW EXECUTE FUNCTION employment.enforce_application_withdrawal();

DROP POLICY IF EXISTS employment_application_select_scope ON employment.applications;
DROP POLICY IF EXISTS employment_application_insert_scope ON employment.applications;
DROP POLICY IF EXISTS employment_application_update_scope ON employment.applications;
CREATE POLICY employment_application_select_scope ON employment.applications
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='employment_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
);
CREATE POLICY employment_application_insert_scope ON employment.applications
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='employment_support'
 AND status='submitted'
 AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
 AND EXISTS(SELECT 1 FROM employment.opportunities o
            WHERE o.id=opportunity_id AND o.tenant_id=authz.current_tenant_id() AND o.active=true)
);
CREATE POLICY employment_application_update_scope ON employment.applications
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='employment_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='employment_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
);
GRANT USAGE ON SCHEMA employment TO hart_runtime;
REVOKE INSERT,UPDATE ON TABLE employment.applications FROM hart_runtime;
GRANT SELECT ON TABLE employment.applications TO hart_runtime;
GRANT INSERT(veteran_id,tenant_id,opportunity_id,status,consent_version,consented_at) ON TABLE employment.applications TO hart_runtime;
GRANT UPDATE(status) ON TABLE employment.applications TO hart_runtime;
COMMIT;
