BEGIN;
CREATE OR REPLACE FUNCTION authz.current_purpose() RETURNS text
LANGUAGE sql STABLE AS $$ SELECT nullif(current_setting('app.purpose',true),'') $$;
DROP POLICY IF EXISTS clinical_scope ON clinical.records;
CREATE POLICY clinical_scope ON clinical.records
USING (tenant_id=authz.current_tenant_id() AND
 ((authz.has_role('clinician') AND authz.current_purpose()='care_delivery') OR
  (EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()) AND authz.current_purpose()='self_access')))
WITH CHECK (tenant_id=authz.current_tenant_id() AND authz.has_role('clinician') AND authz.current_purpose()='care_delivery');
DROP POLICY IF EXISTS psychological_scope ON psychological.records;
CREATE POLICY psychological_scope ON psychological.records
USING (tenant_id=authz.current_tenant_id() AND
 ((authz.has_role('psychologist') AND authz.current_purpose()='psychological_support') OR
  (EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=veteran_id AND v.user_id=authz.current_user_id()) AND authz.current_purpose()='self_access')))
WITH CHECK (tenant_id=authz.current_tenant_id() AND authz.has_role('psychologist') AND authz.current_purpose()='psychological_support');
COMMIT;
