BEGIN;
ALTER TABLE social.applications ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE social.applications DROP CONSTRAINT IF EXISTS social_applications_service_code_check;
ALTER TABLE social.applications ADD CONSTRAINT social_applications_service_code_check
 CHECK(service_code IN ('benefits_navigation','housing_support','employment_referral','education_referral','transport_assistance','family_support'));
ALTER TABLE social.applications DROP CONSTRAINT IF EXISTS social_applications_status_check;
ALTER TABLE social.applications ADD CONSTRAINT social_applications_status_check
 CHECK(status IN ('submitted','under_review','awaiting_information','approved','rejected','withdrawn'));
CREATE INDEX IF NOT EXISTS social_applications_veteran_created_idx ON social.applications(veteran_id,created_at DESC);
GRANT USAGE ON SCHEMA social TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE social.applications TO hart_runtime;
COMMIT;
