CREATE TABLE IF NOT EXISTS hart_users (
 subject TEXT PRIMARY KEY,
 display_name TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS hart_user_roles (
 subject TEXT NOT NULL REFERENCES hart_users(subject) ON DELETE CASCADE,
 role TEXT NOT NULL CHECK(role IN ('veteran','coordinator','social_worker','legal_worker','medical_worker','admin','auditor')),
 PRIMARY KEY(subject,role)
);
CREATE TABLE IF NOT EXISTS veteran_profiles (
 id UUID PRIMARY KEY,
 owner_subject TEXT NOT NULL UNIQUE REFERENCES hart_users(subject),
 preferred_name TEXT NOT NULL DEFAULT '',
 region_code TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS support_cases (
 id UUID PRIMARY KEY,
 title TEXT NOT NULL CHECK(char_length(title) BETWEEN 3 AND 180),
 description TEXT NOT NULL DEFAULT '' CHECK(char_length(description)<=5000),
 category TEXT NOT NULL CHECK(category IN ('social','legal','employment','recovery','navigation','other')),
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','in_progress','waiting','resolved','closed')),
 created_by TEXT NOT NULL REFERENCES hart_users(subject),
 assigned_to TEXT REFERENCES hart_users(subject),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS support_cases_created_by_idx ON support_cases(created_by,created_at DESC);
CREATE INDEX IF NOT EXISTS support_cases_assigned_to_idx ON support_cases(assigned_to,updated_at DESC);
CREATE TABLE IF NOT EXISTS audit_events (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor_subject TEXT NOT NULL,
 action TEXT NOT NULL,
 resource_type TEXT NOT NULL,
 resource_id TEXT NOT NULL DEFAULT '',
 request_id TEXT NOT NULL DEFAULT '',
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS audit_events_actor_idx ON audit_events(actor_subject,occurred_at DESC);
CREATE OR REPLACE FUNCTION prevent_audit_mutation() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'audit_events is append-only'; END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS audit_events_no_update ON audit_events;
CREATE TRIGGER audit_events_no_update BEFORE UPDATE OR DELETE ON audit_events
FOR EACH ROW EXECUTE FUNCTION prevent_audit_mutation();
