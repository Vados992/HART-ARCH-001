BEGIN;
DROP POLICY IF EXISTS tenant_aggregate_metrics_service_write ON analytics.tenant_aggregate_metrics;
CREATE POLICY tenant_aggregate_metrics_service_write ON analytics.tenant_aggregate_metrics
FOR ALL USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='administration'
 AND authz.current_action()='aggregate_support_cases'
 AND authz.has_role('analytics_service')
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='administration'
 AND authz.current_action()='aggregate_support_cases'
 AND authz.has_role('analytics_service')
);
DROP POLICY IF EXISTS support_cases_analytics_read ON public.support_cases;
CREATE POLICY support_cases_analytics_read ON public.support_cases
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND authz.current_purpose()='administration'
 AND authz.current_action()='aggregate_support_cases'
 AND authz.has_role('analytics_service')
);
GRANT EXECUTE ON FUNCTION authz.current_action() TO hart_analytics;
COMMIT;
