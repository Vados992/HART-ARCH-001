BEGIN;

-- Correct the legacy API audit table's tenant boundary. Migration 005 originally
-- contained an escaped newline in this section; this idempotent migration repairs
-- already-initialized databases as well as clean installations.
ALTER TABLE public.audit_events ADD COLUMN IF NOT EXISTS tenant_id uuid;
ALTER TABLE public.audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.audit_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS audit_events_tenant_scope ON public.audit_events;
CREATE POLICY audit_events_tenant_scope ON public.audit_events
  USING (tenant_id = authz.current_tenant_id())
  WITH CHECK (tenant_id = authz.current_tenant_id());

-- The API role is append-only for audit events; it must not read or mutate history.
REVOKE SELECT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER
  ON TABLE public.audit_events FROM hart_runtime;
GRANT INSERT ON TABLE public.audit_events TO hart_runtime;
GRANT USAGE, SELECT ON SEQUENCE public.audit_events_id_seq TO hart_runtime;

COMMIT;
