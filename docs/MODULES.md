# HART functional module registry
| Code | Module | Scope |
|---|---|---|
| HART-ID | Identity & access | OIDC subject mapping, identity proofing, MFA state |
| HART-PROFILE | Veteran profile | Minimum personal profile and verified attributes |
| HART-MED | Medical | Encrypted clinical records; clinician-only write access |
| HART-RECOVERY | Recovery | Individual recovery plans, goals, stages, referrals |
| HART-PSY | Psychological | Separate confidential records; psychologist-only write access |
| HART-SOCIAL | Social | Benefits navigation and service applications |
| HART-LEGAL | Legal | Legal matters, assignments and case notes |
| HART-WORK | Employment | Skills, training and employment opportunities |
| HART-CASE | Case management | Coordinator assignments, status, service requests |
| HART-PARTNERS | Partner network | Verified organizations and referral agreements |
| HART-AI | Assisted navigation | OCR and service navigation; no diagnosis or autonomous decisions |
| HART-ANALYTICS | Analytics | Aggregated minimized metrics only |

Roles: veteran, coordinator, clinician, psychologist, social_worker, legal_advisor, employer_partner, admin, auditor. Role membership alone is insufficient: tenant, assignment, subject ownership, purpose and resource classification must also be checked. RLS is a second enforcement layer, not a replacement for API authorization. Database connections must set app.user_id and app.tenant_id transaction-locally after token validation.
