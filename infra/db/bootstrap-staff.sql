-- Run via psql -X on an approved administrative connection, outside db/init.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path=pg_catalog;
CREATE TEMP TABLE pending_staff (
 subject text NOT NULL CHECK(btrim(subject)<>'' AND length(subject)<=512),
 tenant uuid NOT NULL CHECK(tenant<>'00000000-0000-0000-0000-000000000000'::uuid),
 duty text NOT NULL CHECK(duty IN ('admin','registration_operator','clinician','psychologist')),
 ticket text NOT NULL CHECK(length(btrim(ticket)) BETWEEN 1 AND 128),
 uid uuid NOT NULL DEFAULT gen_random_uuid()
) ON COMMIT DROP;
INSERT INTO pg_temp.pending_staff(subject,tenant,duty,ticket)
VALUES (:'verified_subject',:'tenant_id',:'staff_role',:'change_ticket');
SELECT set_config('app.tenant_id',tenant::text,true) FROM pg_temp.pending_staff;

-- Deliberately refuse to reactivate a disabled user or combine roles.
INSERT INTO authz.identities(subject,user_id,tenant_id)
 SELECT subject,uid,tenant FROM pg_temp.pending_staff;
INSERT INTO authz.user_roles(user_id,role_id,tenant_id)
 SELECT uid,(SELECT id FROM authz.roles WHERE code=duty),tenant FROM pg_temp.pending_staff;
INSERT INTO public.audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id)
 SELECT session_user,'provision_'||duty,'identity',uid::text,ticket,tenant FROM pg_temp.pending_staff;
COMMIT;
