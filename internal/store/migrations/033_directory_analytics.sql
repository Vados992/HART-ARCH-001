BEGIN;
ALTER TABLE partners.organizations ADD COLUMN verified_until timestamptz;
GRANT UPDATE(verified_until) ON partners.organizations TO hart_runtime;
CREATE POLICY directory_validity ON partners.organizations AS RESTRICTIVE FOR SELECT USING (
 authz.has_role('partner_verifier') OR
 (verified_at<=now() AND (verified_until IS NULL OR verified_until>now())));
CREATE INDEX directory_search ON partners.organizations(tenant_id,name,id) WHERE verified_at IS NOT NULL;
ALTER POLICY tenant_aggregate_metrics_read ON analytics.tenant_aggregate_metrics USING (
 tenant_id=authz.current_tenant_id() AND authz.current_purpose()='administration'
 AND authz.current_action()='request' AND cohort_size>=5
 AND (authz.has_role('admin') OR authz.has_role('auditor') OR authz.has_role('coordinator')));
CREATE INDEX metrics_history ON analytics.tenant_aggregate_metrics(tenant_id,metric_date DESC,metric_code);
COMMIT;
