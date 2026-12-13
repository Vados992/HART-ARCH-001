BEGIN;

-- Explicit, tenant-scoped relationship between staff and veteran records.
CREATE TABLE IF NOT EXISTS authz.veteran_assignments (
  veteran_id uuid NOT NULL REFERENCES veteran.profiles(id) ON DELETE CASCADE,
  user_id uuid NOT NULL,
  tenant_id uuid NOT NULL,
  relationship text NOT NULL CHECK (relationship IN ('care_delivery','psychological_support','case_management','social_support','legal_assistance','employment_support')),
  active boolean NOT NULL DEFAULT true,
  valid_from timestamptz NOT NULL DEFAULT now(),
  valid_until timestamptz,
  PRIMARY KEY (veteran_id,user_id,relationship),
  CHECK (valid_until IS NULL OR valid_until > valid_from)
);
CREATE INDEX IF NOT EXISTS veteran_assignments_user_scope
  ON authz.veteran_assignments(tenant_id,user_id,relationship) WHERE active;

CREATE OR REPLACE FUNCTION authz.current_request_id() RETURNS text
LANGUAGE sql STABLE AS $$ SELECT nullif(current_setting('app.request_id',true),'') $$;
CREATE OR REPLACE FUNCTION authz.current_step_up() RETURNS boolean
LANGUAGE sql STABLE AS $$ SELECT coalesce(nullif(current_setting('app.step_up',true),'')::boolean,false) $$;

CREATE OR REPLACE FUNCTION authz.has_veteran_assignment(target_veteran uuid, required_relationship text)
RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path=pg_catalog,authz AS $$
 SELECT EXISTS (
   SELECT 1 FROM authz.veteran_assignments a
   WHERE a.veteran_id=target_veteran
     AND a.user_id=authz.current_user_id()
     AND a.tenant_id=authz.current_tenant_id()
     AND a.relationship=required_relationship
     AND a.active=true
     AND a.valid_from<=now()
     AND (a.valid_until IS NULL OR a.valid_until>now())
 )
$$;

-- Staff access to sensitive records requires an explicit active assignment and purpose.
-- Administrative roles do not bypass clinical/psychological confidentiality.
DROP POLICY IF EXISTS clinical_scope ON clinical.records;
CREATE POLICY clinical_scope ON clinical.records
USING (
 tenant_id=authz.current_tenant_id() AND (
  (EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
   AND authz.current_purpose()='self_access')
  OR
  (authz.has_role('clinician')
   AND authz.has_veteran_assignment(veteran_id,'care_delivery')
   AND authz.current_purpose()='care_delivery'
   AND authz.current_step_up())
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('clinician')
 AND authz.has_veteran_assignment(veteran_id,'care_delivery')
 AND authz.current_purpose()='care_delivery'
 AND authz.current_step_up()
);

DROP POLICY IF EXISTS psychological_scope ON psychological.records;
CREATE POLICY psychological_scope ON psychological.records
USING (
 tenant_id=authz.current_tenant_id() AND (
  (EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
   AND authz.current_purpose()='self_access')
  OR
  (authz.has_role('psychologist')
   AND authz.has_veteran_assignment(veteran_id,'psychological_support')
   AND authz.current_purpose()='psychological_support'
   AND authz.current_step_up())
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('psychologist')
 AND authz.has_veteran_assignment(veteran_id,'psychological_support')
 AND authz.current_purpose()='psychological_support'
 AND authz.current_step_up()
);

-- Remove broad tenant-wide write checks from ordinary domains. Writes must target
-- the veteran owned by the subject or an explicitly assigned case relationship.
DROP POLICY IF EXISTS recovery_scope ON recovery.plans;
CREATE POLICY recovery_scope ON recovery.plans
USING (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR authz.has_role('admin')
  OR authz.has_role('coordinator')
  AND authz.has_veteran_assignment(veteran_id,'case_management')
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (authz.has_role('coordinator') AND authz.has_veteran_assignment(veteran_id,'case_management'))
 )
);

DROP POLICY IF EXISTS social_scope ON social.applications;
CREATE POLICY social_scope ON social.applications
USING (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (authz.has_role('social_worker') AND authz.has_veteran_assignment(veteran_id,'social_support'))
  OR authz.has_role('admin')
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (authz.has_role('social_worker') AND authz.has_veteran_assignment(veteran_id,'social_support'))
 )
);

DROP POLICY IF EXISTS legal_scope ON legal.matters;
CREATE POLICY legal_scope ON legal.matters
USING (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (authz.has_role('legal_advisor') AND authz.has_veteran_assignment(veteran_id,'legal_assistance'))
  OR authz.has_role('admin')
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id() AND (
  EXISTS (SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (authz.has_role('legal_advisor') AND authz.has_veteran_assignment(veteran_id,'legal_assistance'))
 )
);

COMMIT;
