-- Use psql -X as the restricted migration owner on a synthetic test installation.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path=pg_catalog;
SELECT set_config('app.tenant_id',:'tenant_id'::uuid::text,true);
SELECT set_config('app.user_id',:'veteran_user_id'::uuid::text,true);
CREATE TEMP TABLE pending_route (
 purpose text NOT NULL CHECK(purpose IN ('care_delivery','psychological_support')),
 staff uuid NOT NULL, expires timestamptz NOT NULL CHECK(expires>now()),
 ticket text NOT NULL CHECK(length(btrim(ticket)) BETWEEN 1 AND 128)
) ON COMMIT DROP;
INSERT INTO pg_temp.pending_route VALUES (:'purpose',:'specialist_id',:'expires_at',:'change_ticket');
DO $$
DECLARE v uuid;
BEGIN
 SELECT p.id INTO STRICT v FROM veteran.profiles p
 JOIN authz.identities i ON i.tenant_id=p.tenant_id AND i.user_id=p.user_id AND i.active
 WHERE p.user_id=authz.current_user_id() AND p.tenant_id=authz.current_tenant_id() AND authz.has_role('veteran');
 INSERT INTO authz.care_routes(tenant_id,veteran_id,purpose,specialist,expires_at)
 SELECT i.tenant_id,v,t.purpose,t.staff,t.expires FROM pg_temp.pending_route t
 JOIN authz.identities i ON i.user_id=t.staff AND i.active
 JOIN authz.user_roles u ON u.tenant_id=i.tenant_id AND u.user_id=i.user_id
 JOIN authz.roles r ON r.id=u.role_id
 WHERE i.tenant_id=authz.current_tenant_id() AND i.user_id<>authz.current_user_id()
 AND r.code=CASE t.purpose WHEN 'care_delivery' THEN 'clinician' ELSE 'psychologist' END
 ON CONFLICT(tenant_id,veteran_id,purpose) DO UPDATE SET specialist=excluded.specialist,expires_at=excluded.expires_at;
 IF NOT FOUND THEN RAISE EXCEPTION 'No eligible specialist in this organisation'; END IF;
 INSERT INTO public.audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id)
 SELECT session_user,'route','visit',staff::text,ticket,authz.current_tenant_id() FROM pg_temp.pending_route;
END $$;
COMMIT;
