BEGIN;

ALTER TABLE authz.roles DROP CONSTRAINT IF EXISTS roles_code_check;
ALTER TABLE authz.roles ADD CONSTRAINT roles_code_check CHECK (
 code IN ('veteran','coordinator','clinician','psychologist','social_worker','legal_advisor','employer_partner','admin','auditor','analytics_service')
);

CREATE TABLE IF NOT EXISTS analytics.tenant_aggregate_metrics (
 tenant_id uuid NOT NULL,
 metric_date date NOT NULL,
 metric_code text NOT NULL,
 dimension jsonb NOT NULL DEFAULT '{}',
 metric_value bigint NOT NULL CHECK(metric_value>=0),
 cohort_size integer NOT NULL CHECK(cohort_size>=5),
 refreshed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(tenant_id,metric_date,metric_code,dimension)
);
ALTER TABLE analytics.tenant_aggregate_metrics ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics.tenant_aggregate_metrics FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_aggregate_metrics_read ON analytics.tenant_aggregate_metrics;
CREATE POLICY tenant_aggregate_metrics_read ON analytics.tenant_aggregate_metrics
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND (authz.has_role('admin') OR authz.has_role('auditor') OR authz.has_role('coordinator'))
);

DROP POLICY IF EXISTS tenant_aggregate_metrics_service_write ON analytics.tenant_aggregate_metrics;
CREATE POLICY tenant_aggregate_metrics_service_write ON analytics.tenant_aggregate_metrics
FOR ALL USING (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('analytics_service')
)
WITH CHECK (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('analytics_service')
);

DROP POLICY IF EXISTS support_cases_analytics_read ON public.support_cases;
CREATE POLICY support_cases_analytics_read ON public.support_cases
FOR SELECT USING (
 tenant_id=authz.current_tenant_id()
 AND authz.has_role('analytics_service')
);

GRANT USAGE ON SCHEMA analytics TO hart_runtime;
GRANT SELECT,INSERT,UPDATE,DELETE ON TABLE analytics.tenant_aggregate_metrics TO hart_runtime;

COMMIT;
