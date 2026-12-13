BEGIN;

-- Identity-provider subjects are mapped to internal UUID principals by a trusted
-- provisioning process. Never create or update these mappings from a public API.
CREATE TABLE IF NOT EXISTS authz.identities (
  subject text PRIMARY KEY,
  user_id uuid NOT NULL UNIQUE,
  tenant_id uuid NOT NULL,
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Legacy case table is brought under the same tenant boundary as the modular schemas.
ALTER TABLE support_cases ADD COLUMN IF NOT EXISTS tenant_id uuid;
CREATE INDEX IF NOT EXISTS support_cases_tenant_updated_idx ON support_cases(tenant_id,updated_at DESC);
ALTER TABLE support_cases ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_cases FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS support_cases_request_scope ON support_cases;
CREATE POLICY support_cases_request_scope ON support_cases
USING (
 tenant_id=authz.current_tenant_id()
 AND (
   created_by=current_setting('app.subject',true)
   OR assigned_to=current_setting('app.subject',true)
   OR (authz.has_role('coordinator') AND EXISTS (
      SELECT 1 FROM authz.case_assignments ca
      WHERE ca.case_id=support_cases.id
        AND ca.user_id=authz.current_user_id()
        AND ca.tenant_id=authz.current_tenant_id()
        AND ca.active=true
   ))
 )
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND created_by=current_setting('app.subject',true)
);

-- Tenant-scope the legacy append-only audit table used by the current API.\nALTER TABLE audit_events ADD COLUMN IF NOT EXISTS tenant_id uuid;\nALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;\nALTER TABLE audit_events FORCE ROW LEVEL SECURITY;\nDROP POLICY IF EXISTS audit_events_tenant_scope ON audit_events;\nCREATE POLICY audit_events_tenant_scope ON audit_events\nUSING (tenant_id=authz.current_tenant_id())\nWITH CHECK (tenant_id=authz.current_tenant_id());\n\n-- Prevent API identities from reading or modifying audit history outside their tenant.
ALTER TABLE audit.events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit.events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS audit_events_request_scope ON audit.events;
CREATE POLICY audit_events_request_scope ON audit.events
USING (tenant_id=authz.current_tenant_id())
WITH CHECK (tenant_id=authz.current_tenant_id());

COMMIT;
