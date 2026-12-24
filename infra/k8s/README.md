# HART Kubernetes deployment baseline

This directory contains a deployment template, not a deployed production environment. All values beginning with REPLACE_WITH must be replaced and reviewed before applying.

See [the release controls](../../docs/PROTECTION_UA.md) before configuring this template. The API requires a read-only hart-field-keys mount, authorized OIDC clients, a release UUID and independent tenant approvals. The API probe checks database controls. It cannot certify tenant approval.

## Prerequisites

- A Kubernetes cluster with at least two worker nodes, RBAC and Pod Security Admission configured.
- NGINX Ingress Controller and a TLS certificate provisioned into the hart namespace as secret hart-api-tls.
- Metrics Server for HorizontalPodAutoscaler.
- A managed PostgreSQL 16+ database with TLS enabled.
- A secret manager or external secret operator used to provision Kubernetes Secrets. Do not commit Secret manifests or credentials.
- An immutable API image reference. Replace the placeholder image in deployment.yaml and migration-job.yaml with the same approved image tag or digest.

## Required secrets

Create these secrets through the approved secret-management process:

- hart-db-runtime: key database-url. The account must be NOSUPERUSER, NOBYPASSRLS and must not own protected tables.
- hart-db-migration: key database-url. This account is used only by the one-shot migration Job and is never injected into the API Deployment.
- hart-idp-client: keys client-id and client-secret.
- hart-db-analytics: key database-url. This login must be the separate hart_analytics role, not the API runtime or migration account.
- hart-sla-identity: key subject. Use one active sla_service identity and one scheduled job per tenant.
- hart-analytics-identity: key subject. The subject must map to an active authz identity with the analytics_service role in exactly one tenant.
- hart-api-tls: TLS certificate and private key for the approved API hostname.

The ConfigMap contains placeholders for the approved IdP issuer, introspection endpoint, audience and browser origin. These are configuration values, not credentials.

## Release sequence

1. Review and replace the image digest, API hostname, CORS origin, IdP endpoint, issuer and audience.
2. Provision the database roles, grants, network access and TLS certificates outside this repository.
3. Build and scan the immutable API image; record its digest.
4. Before each release, remove the previous completed migration Job if it exists:
   kubectl -n hart delete job hart-db-migrate --ignore-not-found
5. Render and review the manifests:
   kubectl kustomize infra/k8s
6. Apply the bundle:
   kubectl apply -k infra/k8s
7. Wait for the migration Job to complete successfully before routing traffic:
   kubectl -n hart wait --for=condition=complete job/hart-db-migrate --timeout=10m
8. Confirm API rollout and readiness:
   kubectl -n hart rollout status deployment/hart-api
   kubectl -n hart get pods,svc,ingress,hpa,pdb
9. Verify database migration version, RLS integration tests, backup/restore, audit delivery and monitoring before enabling real users.

## Security notes

- The API Deployment receives only the runtime database URL. The migration Job receives only the migration database URL. The analytics CronJob receives only the analytics database URL and its tenant-specific workload subject.
- Containers run as non-root, with read-only root filesystem, no privilege escalation, dropped Linux capabilities and RuntimeDefault seccomp.
- The API Service is ClusterIP; public exposure is through the TLS Ingress only.
- NetworkPolicy restricts inbound API traffic to the configured ingress-controller namespace/label. Namespace ingress and egress default to deny. Replace TEST-NET placeholders with exact approved database and IdP endpoints. Verify DNS, CNI enforcement and all policy combinations on the chosen cluster. No external delivery path is allowed by this template.
- The Ingress Controller, TLS secret, certificate rotation, DNS, WAF/rate limiting and external load balancer are infrastructure prerequisites, not provisioned here.
- The HPA requires Metrics Server. Configure cluster autoscaling, topology spread, anti-affinity, node pools, disruption budgets and capacity limits for the target environment.
- KMS/HSM-backed encryption, managed secret rotation, immutable external audit storage, tested point-in-time recovery, monitoring/alerting, disaster recovery exercises, load tests and independent penetration tests remain release gates.

Do not deploy with placeholder values. This baseline does not constitute production approval.
