ALTER TABLE hart_user_roles DROP CONSTRAINT IF EXISTS hart_user_roles_role_check;
ALTER TABLE hart_user_roles ADD CONSTRAINT hart_user_roles_role_check CHECK(role IN ('veteran','coordinator','case_manager','social_worker','legal_worker','medical_worker','psychologist','employment_counselor','partner_manager','admin','auditor'));

CREATE TABLE IF NOT EXISTS care_assignments (
 id UUID PRIMARY KEY, veteran_subject TEXT NOT NULL REFERENCES hart_users(subject),
 staff_subject TEXT NOT NULL REFERENCES hart_users(subject),
 domain TEXT NOT NULL CHECK(domain IN ('medical','psychological','social','legal','recovery','employment')),
 purpose TEXT NOT NULL CHECK(char_length(purpose) BETWEEN 3 AND 200),
 active BOOLEAN NOT NULL DEFAULT true, approved_by TEXT NOT NULL REFERENCES hart_users(subject),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE(veteran_subject,staff_subject,domain)
);
CREATE INDEX IF NOT EXISTS care_assignments_staff_idx ON care_assignments(staff_subject,domain) WHERE active;

CREATE TABLE IF NOT EXISTS module_records (
 id UUID PRIMARY KEY, module TEXT NOT NULL CHECK(module IN ('profile','recovery','social','legal','work','partners','ai','analytics')),
 owner_subject TEXT NOT NULL REFERENCES hart_users(subject), assigned_subject TEXT REFERENCES hart_users(subject),
 record_type TEXT NOT NULL CHECK(char_length(record_type) BETWEEN 2 AND 80),
 payload JSONB NOT NULL CHECK(pg_column_size(payload)<=32768),
 created_by TEXT NOT NULL REFERENCES hart_users(subject), created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS module_records_owner_idx ON module_records(module,owner_subject,created_at DESC);
CREATE INDEX IF NOT EXISTS module_records_assigned_idx ON module_records(module,assigned_subject,updated_at DESC);

CREATE TABLE IF NOT EXISTS medical_records (
 id UUID PRIMARY KEY, veteran_subject TEXT NOT NULL REFERENCES hart_users(subject),
 clinician_subject TEXT NOT NULL REFERENCES hart_users(subject), record_type TEXT NOT NULL CHECK(char_length(record_type) BETWEEN 2 AND 80),
 ciphertext BYTEA NOT NULL, nonce BYTEA NOT NULL, key_version TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS medical_records_veteran_idx ON medical_records(veteran_subject,created_at DESC);
CREATE TABLE IF NOT EXISTS psychological_records (
 id UUID PRIMARY KEY, veteran_subject TEXT NOT NULL REFERENCES hart_users(subject),
 clinician_subject TEXT NOT NULL REFERENCES hart_users(subject), record_type TEXT NOT NULL CHECK(char_length(record_type) BETWEEN 2 AND 80),
 ciphertext BYTEA NOT NULL, nonce BYTEA NOT NULL, key_version TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS psychological_records_veteran_idx ON psychological_records(veteran_subject,created_at DESC);

CREATE TABLE IF NOT EXISTS audit_outbox (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, event_id UUID NOT NULL UNIQUE,
 actor_subject TEXT NOT NULL, action TEXT NOT NULL, resource_type TEXT NOT NULL, resource_id TEXT NOT NULL DEFAULT '',
 purpose TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '', occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(), exported_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS audit_outbox_pending_idx ON audit_outbox(occurred_at) WHERE exported_at IS NULL;

CREATE TABLE IF NOT EXISTS integration_configs (
 provider TEXT PRIMARY KEY CHECK(provider IN ('diia','veteran_registry','esoz','nszu')),
 enabled BOOLEAN NOT NULL DEFAULT false, environment TEXT NOT NULL DEFAULT 'sandbox' CHECK(environment IN ('sandbox','production')),
 base_url TEXT, token_url TEXT, scopes TEXT[] NOT NULL DEFAULT '{}', updated_by TEXT REFERENCES hart_users(subject), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE module_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE module_records FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS module_records_access ON module_records;
CREATE POLICY module_records_access ON module_records USING (
 owner_subject=current_setting('app.subject',true)
 OR assigned_subject=current_setting('app.subject',true)
 OR position(',admin,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
) WITH CHECK (
 owner_subject=current_setting('app.subject',true)
 OR (assigned_subject IS NULL AND created_by=current_setting('app.subject',true))
 OR position(',admin,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
);

ALTER TABLE medical_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE medical_records FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS medical_records_access ON medical_records;
CREATE POLICY medical_records_access ON medical_records USING (
 veteran_subject=current_setting('app.subject',true)
 OR (clinician_subject=current_setting('app.subject',true)
 AND current_setting('app.purpose',true)='treatment'
 AND position(',medical_worker,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 AND EXISTS(SELECT 1 FROM care_assignments a WHERE a.veteran_subject=medical_records.veteran_subject AND a.staff_subject=current_setting('app.subject',true) AND a.domain='medical' AND a.active=true))
) WITH CHECK (
 clinician_subject=current_setting('app.subject',true)
 AND current_setting('app.purpose',true)='treatment'
 AND position(',medical_worker,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 AND EXISTS(SELECT 1 FROM care_assignments a WHERE a.veteran_subject=medical_records.veteran_subject AND a.staff_subject=current_setting('app.subject',true) AND a.domain='medical' AND a.active=true)
);

ALTER TABLE psychological_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE psychological_records FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS psychological_records_access ON psychological_records;
CREATE POLICY psychological_records_access ON psychological_records USING (
 veteran_subject=current_setting('app.subject',true)
 OR (clinician_subject=current_setting('app.subject',true)
 AND current_setting('app.purpose',true)='treatment'
 AND position(',psychologist,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 AND EXISTS(SELECT 1 FROM care_assignments a WHERE a.veteran_subject=psychological_records.veteran_subject AND a.staff_subject=current_setting('app.subject',true) AND a.domain='psychological' AND a.active=true))
) WITH CHECK (
 clinician_subject=current_setting('app.subject',true)
 AND current_setting('app.purpose',true)='treatment'
 AND position(',psychologist,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 AND EXISTS(SELECT 1 FROM care_assignments a WHERE a.veteran_subject=psychological_records.veteran_subject AND a.staff_subject=current_setting('app.subject',true) AND a.domain='psychological' AND a.active=true)
);

-- Case records also receive database-enforced row isolation.
ALTER TABLE support_cases ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_cases FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS support_cases_access ON support_cases;
CREATE POLICY support_cases_access ON support_cases USING (
 created_by=current_setting('app.subject',true)
 OR assigned_to=current_setting('app.subject',true)
 OR position(',coordinator,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 OR position(',case_manager,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 OR position(',admin,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 OR position(',auditor,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
) WITH CHECK (
 created_by=current_setting('app.subject',true)
 OR assigned_to=current_setting('app.subject',true)
 OR position(',coordinator,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 OR position(',case_manager,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
 OR position(',admin,' in ','||coalesce(current_setting('app.roles',true),'')||',')>0
);

ALTER TABLE care_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE care_assignments FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS care_assignments_visible ON care_assignments;
CREATE POLICY care_assignments_visible ON care_assignments FOR SELECT USING (
 veteran_subject=current_setting('app.subject',true)
 OR staff_subject=current_setting('app.subject',true)
);

-- Runtime cannot grant roles, create care assignments or edit connector configuration.
REVOKE INSERT,UPDATE,DELETE ON hart_user_roles,care_assignments,integration_configs FROM hart_runtime;
GRANT SELECT ON hart_user_roles,care_assignments TO hart_runtime;
