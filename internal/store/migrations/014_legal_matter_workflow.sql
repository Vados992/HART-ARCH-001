BEGIN;
ALTER TABLE legal.matters
 ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN IF NOT EXISTS matter_code text NOT NULL DEFAULT 'other';
-- Normalize the legacy default before applying the new finite-state constraint.
UPDATE legal.matters SET status='submitted' WHERE status='open';
ALTER TABLE legal.matters ALTER COLUMN status SET DEFAULT 'submitted';
UPDATE legal.matters SET status='submitted' WHERE status='open';
ALTER TABLE legal.matters ALTER COLUMN status SET DEFAULT 'submitted';
ALTER TABLE legal.matters DROP CONSTRAINT IF EXISTS legal_matters_status_check;
ALTER TABLE legal.matters ADD CONSTRAINT legal_matters_status_check
 CHECK(status IN ('submitted','under_review','awaiting_information','resolved','closed','withdrawn'));
ALTER TABLE legal.matters DROP CONSTRAINT IF EXISTS legal_matters_summary_length_check;
ALTER TABLE legal.matters DROP CONSTRAINT IF EXISTS legal_matters_matter_code_check;
ALTER TABLE legal.matters ADD CONSTRAINT legal_matters_matter_code_check
 CHECK(matter_code IN ('benefits_appeal','housing_dispute','employment_rights','compensation_claim','document_assistance','family_law_referral','other'));
CREATE INDEX IF NOT EXISTS legal_matters_veteran_created_idx
 ON legal.matters(veteran_id,created_at DESC);
CREATE INDEX IF NOT EXISTS legal_matters_assignee_status_idx
 ON legal.matters(tenant_id,assigned_to,status,created_at DESC)
 WHERE assigned_to IS NOT NULL;

DROP POLICY IF EXISTS legal_scope ON legal.matters;
CREATE POLICY legal_scope ON legal.matters
USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND (
  EXISTS (SELECT 1 FROM veteran.profiles v
          WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (
   authz.has_role('legal_advisor')
   AND assigned_to=authz.current_user_id()
   AND authz.has_veteran_assignment(veteran_id,'legal_assistance')
  )
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='legal_assistance'
 AND (
  EXISTS (SELECT 1 FROM veteran.profiles v
          WHERE v.id=veteran_id AND v.user_id=authz.current_user_id())
  OR (
   authz.has_role('legal_advisor')
   AND assigned_to=authz.current_user_id()
   AND authz.has_veteran_assignment(veteran_id,'legal_assistance')
  )
 )
);
GRANT USAGE ON SCHEMA legal TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE legal.matters TO hart_runtime;
COMMIT;
