# HART-ARCH-001 — Architecture baseline

HART coordinates civilian support journeys, referrals and case ownership. It does not replace state registries, clinical systems, professional judgement or emergency services. It must not store operational military location, unit movement, combat plans or command data.

A modular monolith is the initial design: one Go API, PostgreSQL and bounded internal packages. Service extraction is deferred until evidence justifies it. Docker Compose is development-only.

Target domains: HART-ID, PROFILE, MED (restricted medical documents), RECOVERY, PSY (separate psychological records), SOCIAL, LEGAL, WORK, CASE, PARTNERS, AI (assistive only), ANALYTICS (aggregated/de-identified). Current code implements a narrow CASE foundation, identity introspection and connector readiness only.

Identity subject comes from OAuth 2.0 introspection. Roles are provisioned by trusted administrators; self-registration never grants staff privileges. Case access is owner/assignee by default. Coordinator/admin/auditor roles can list all cases. This is not a complete production ABAC model. Before sensitive domains are enabled, implement purpose-bound authorization and PostgreSQL RLS.

Proposed, unvalidated targets: MVP availability 99.5%; national service 99.9%; RPO 15 minutes; RTO 4 hours. Validate with load tests and restore drills before treating these as commitments.
