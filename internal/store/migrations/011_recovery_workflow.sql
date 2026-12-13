BEGIN;
ALTER TABLE recovery.plans ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS recovery_plans_tenant_created_idx ON recovery.plans(tenant_id,created_at DESC);
GRANT USAGE ON SCHEMA recovery TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE recovery.plans TO hart_runtime;
COMMIT;
