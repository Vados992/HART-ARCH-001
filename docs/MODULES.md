# HART functional module registry

| Code | Module | Scope | Current implementation state |
|---|---|---|---|
| HART-ID | Identity & access | OIDC subject mapping, identity proofing, MFA and access lifecycle | RFC 7662 middleware and trusted subject/tenant mapping implemented; production IdP provisioning, MFA and step-up remain incomplete |
| HART-PROFILE | Veteran profile | Minimum personal profile and verified attributes | Self-service GET/PUT API with tenant RLS |
| HART-MED | Medical | Encrypted clinical records; clinician-only write access | Schema and sensitive-data RLS foundation only; no API exposed |
| HART-RECOVERY | Recovery | Individual recovery plans, goals, stages and referrals | Veteran plan lifecycle plus assigned coordinator queue and status review; milestones/referrals/outcomes incomplete |
| HART-PSY | Psychological | Separate confidential records; psychologist-only write access | Schema and sensitive-data RLS foundation only; no API exposed |
| HART-SOCIAL | Social | Benefits navigation and service applications | Veteran create/list/withdraw plus assigned social-worker queue and review transitions; evidence/notifications/closure incomplete |
| HART-LEGAL | Legal | Legal matters, assignments and case notes | Controlled-code intake, coordinator assignment and assigned-advisor status workflow; evidence and encrypted notes incomplete |
| HART-WORK | Employment | Opportunities, applications and employment support | Active opportunity directory plus veteran-owned internal application create/list/withdraw; publisher role and employer workflows remain incomplete |
| HART-CASE | Case management | Coordinator assignments, status, service requests and escalation | Tenant-scoped request list/create, coordinator assignment/reassignment and assigned-staff status transitions; SLA worker, in-app escalations, history, confirmation, appeals and encrypted general attachments implemented. External delivery pending |
| HART-PARTNERS | Partner network | Verified organizations and consent-based referrals | Verified directory plus veteran-owned internal referral create/list/withdraw; external partner delivery remains disabled |
| HART-AI | Assisted navigation | OCR and service navigation; no diagnosis or autonomous decisions | Deterministic verified-directory retrieval only; no generative model service |
| HART-ANALYTICS | Analytics | Aggregated minimized metrics only | Initial tenant-scoped cohort-suppressed support-case aggregates and summary API |

Roles: veteran, coordinator, clinician, psychologist, social_worker, legal_advisor, employer_partner, admin, auditor, partner_verifier, opportunity_publisher and analytics_service. Role membership alone is insufficient: tenant, assignment, subject ownership, purpose and resource classification must also be checked. RLS is a second enforcement layer, not a replacement for API authorization. Database connections must set app.user_id, app.tenant_id, app.subject, app.purpose, app.action and related request attributes transaction-locally after token validation.

Clinical and psychological data remain inaccessible through the current HTTP API. The service directory is read-only and tenant-scoped. The analytics service emits aggregate counts only and suppresses groups with fewer than five distinct veterans; this is a minimum safeguard, not a formal differential-privacy guarantee.
