BEGIN;
CREATE TABLE IF NOT EXISTS partners.referrals (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 veteran_id uuid NOT NULL REFERENCES veteran.profiles(id),
 tenant_id uuid NOT NULL,
 organization_id uuid NOT NULL REFERENCES partners.organizations(id),
 service_type text NOT NULL CHECK(service_type IN ('medical','rehabilitation','psychological','social','legal','employment','education','housing','benefits')),
 organization_name_snapshot text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'submitted' CHECK(status IN ('submitted','withdrawn')),
 consent_version text NOT NULL CHECK(consent_version='1.0'),
 consented_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE partners.referrals ADD COLUMN IF NOT EXISTS organization_name_snapshot text NOT NULL DEFAULT '';
UPDATE partners.referrals r SET organization_name_snapshot=o.name
FROM partners.organizations o
WHERE r.organization_id=o.id AND r.organization_name_snapshot='';
CREATE OR REPLACE FUNCTION partners.populate_referral_snapshot() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,partners
AS $body$
BEGIN
 SELECT o.name INTO NEW.organization_name_snapshot
 FROM partners.organizations o
 WHERE o.id=NEW.organization_id
   AND o.tenant_id=NEW.tenant_id
   AND o.verified_at IS NOT NULL
   AND NEW.service_type=ANY(o.service_types);
 IF NOT FOUND THEN
  RAISE EXCEPTION 'verified partner or service type not found' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS partner_referral_snapshot_before_insert ON partners.referrals;
CREATE TRIGGER partner_referral_snapshot_before_insert
BEFORE INSERT ON partners.referrals
FOR EACH ROW EXECUTE FUNCTION partners.populate_referral_snapshot();

CREATE OR REPLACE FUNCTION partners.enforce_referral_withdrawal() RETURNS trigger
LANGUAGE plpgsql
SET search_path=pg_catalog,partners
AS $body$
BEGIN
 IF OLD.status<>'submitted' OR NEW.status<>'withdrawn' THEN
  RAISE EXCEPTION 'only submitted referrals may be withdrawn' USING ERRCODE='23514';
 END IF;
 NEW.updated_at=now();
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS partner_referral_status_transition ON partners.referrals;
CREATE TRIGGER partner_referral_status_transition
BEFORE UPDATE OF status ON partners.referrals
FOR EACH ROW EXECUTE FUNCTION partners.enforce_referral_withdrawal();

CREATE INDEX IF NOT EXISTS partner_referrals_veteran_created_idx
 ON partners.referrals(veteran_id,created_at DESC);
CREATE INDEX IF NOT EXISTS partner_referrals_org_status_idx
 ON partners.referrals(tenant_id,organization_id,status,created_at DESC);
ALTER TABLE partners.referrals ENABLE ROW LEVEL SECURITY;
ALTER TABLE partners.referrals FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS partner_referral_owner_scope ON partners.referrals;
DROP POLICY IF EXISTS partner_referral_select_scope ON partners.referrals;
DROP POLICY IF EXISTS partner_referral_insert_scope ON partners.referrals;
DROP POLICY IF EXISTS partner_referral_update_scope ON partners.referrals;
CREATE POLICY partner_referral_select_scope ON partners.referrals
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='social_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v
            WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
);
CREATE POLICY partner_referral_insert_scope ON partners.referrals
FOR INSERT WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='social_support'
 AND status='submitted'
 AND EXISTS(SELECT 1 FROM veteran.profiles v
            WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
 AND EXISTS(SELECT 1 FROM partners.organizations o
            WHERE o.id=organization_id
              AND o.tenant_id=authz.current_tenant_id()
              AND o.verified_at IS NOT NULL
              AND service_type=ANY(o.service_types))
);
-- Withdrawal must remain possible if a partner is later suspended or delisted.
CREATE POLICY partner_referral_update_scope ON partners.referrals
FOR UPDATE USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='social_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v
            WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='social_support'
 AND EXISTS(SELECT 1 FROM veteran.profiles v
            WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
);
GRANT USAGE ON SCHEMA partners TO hart_runtime;
REVOKE INSERT,UPDATE ON TABLE partners.referrals FROM hart_runtime;
GRANT SELECT ON TABLE partners.referrals TO hart_runtime;
GRANT INSERT(veteran_id,tenant_id,organization_id,service_type,status,consent_version,consented_at) ON TABLE partners.referrals TO hart_runtime;
GRANT UPDATE(status) ON TABLE partners.referrals TO hart_runtime;
COMMIT;
