# HART security and operational governance baseline

Status: required operating controls for a limited pilot. This document is a control baseline, not evidence that controls are already implemented or legally approved.

## 1. Data classification and permitted use

| Class | Examples | Default handling |
|---|---|---|
| Public | Public service descriptions, published partner contacts | May be public after owner approval |
| Internal | Operational procedures, non-sensitive metrics | Authenticated staff access |
| Confidential | Veteran identity, contact details, case assignments, legal matters | Least-privilege access, encryption in transit and at rest, access logging |
| Special category / highly sensitive | Health, rehabilitation, psychological records, disability and other legally protected data | Separate purpose-bound access, explicit legal basis, strict role and assignment checks, enhanced audit, no use in development |

Use synthetic data in development, CI, demonstrations, and training. Do not copy production records into test environments. Do not send sensitive records to general-purpose AI services or external partners unless a documented legal basis, contract, DPIA, security assessment, and purpose-specific approval permit it.

## 2. Roles and separation of duties

- Veteran: access only to their own profile, cases, consents, and permitted service records.
- Coordinator: access only to cases assigned to them and the minimum information required to coordinate services.
- Social worker / legal adviser: access only to assigned matters within their professional purpose.
- Medical / psychological professional: separate purpose-bound access to relevant records; no broad access by virtue of general staff role.
- Administrator: manages configuration and accounts; administrative status must not silently grant clinical or psychological record access.
- Auditor: read-only access to approved audit evidence and minimized reporting data, not unrestricted case content.
- Security operator: manages incidents and infrastructure; no routine business access to case content.

All privileged access must be individually attributable. Shared accounts are prohibited. Emergency/break-glass access, if implemented, must require justification, time limits, enhanced logging, and retrospective review.

## 3. Identity, authentication, and authorization

Before pilot access:
- Use a managed OIDC identity provider with MFA enforced by policy for all staff and step-up authentication for highly sensitive operations.
- Validate token signature/introspection, issuer, audience, expiry, not-before, and client binding; reject missing or malformed claims.
- Require server-side authorization on every endpoint. UI hiding is not authorization.
- Enforce tenant, ownership, assignment, role, purpose, and consent constraints in the service layer and PostgreSQL RLS where applicable.
- Test both positive and negative access paths, including cross-user, cross-tenant, unassigned case, wrong purpose, expired token, revoked token, and privilege escalation.
- Keep migration credentials separate from runtime credentials. Runtime roles must not own protected tables or bypass RLS.
- Store secrets in a managed secret store; rotate credentials and document revocation.

The current repository does not establish that an identity provider has MFA/step-up configured. This must be verified with the selected provider and documented before pilot approval.

## 4. Audit and privacy

Record, at minimum: actor ID, action, resource type and ID, timestamp, outcome, purpose, correlation ID, and authorization context. Do not place medical narratives, access tokens, passwords, or unnecessary personal data in logs.

Before processing real data, the responsible organization must:
- Identify controller(s), processor(s), joint-controller roles where applicable, and DPO/privacy contact.
- Document purposes, lawful basis, special-category condition, data sources, recipients, transfers, and retention periods.
- Complete a DPIA where required and obtain legal/privacy approval.
- Publish clear notices and consent flows where consent is the applicable basis; consent must not be used as a substitute for another lawful basis.
- Define access, correction, restriction, objection, erasure, portability, and complaint workflows.
- Approve retention and secure deletion schedules for records, audit logs, backups, and exports.
- Execute data-processing agreements and security schedules with processors and partners.

Append-only database triggers are not equivalent to tamper-proof external audit. Production audit evidence must be exported to a separately administered, access-controlled, integrity-protected destination, with monitoring for delivery failures.

## 5. Backup, recovery, and continuity

- Encrypt backups in transit and at rest; keep at least one protected off-site copy in a separate account/security boundary.
- Restrict backup and restore permissions; separate key administration from database administration.
- Define business-approved RPO and RTO before pilot.
- Monitor backup completion, age, size, checksum, and storage availability.
- Run scheduled restore drills into isolated infrastructure; record duration, row/schema validation, exceptions, and approver.
- Document incident-time restore authority and communications.
- Never treat a successful dump or archive listing as proof of recoverability.

## 6. Incident response

The operating organization must name an incident commander, security contact, privacy/DPO contact, technical on-call owner, and deputy for each role. Establish a monitored reporting channel and an escalation rota before pilot.

For suspected unauthorized access or disclosure:
1. Triage and record the report; preserve relevant logs and evidence.
2. Contain affected accounts, tokens, integrations, or infrastructure without destroying evidence.
3. Assess data, individuals, systems, recipients, geography, and ongoing exposure.
4. Escalate promptly to the controller, DPO/privacy lead, and legal counsel.
5. Determine notification duties and deadlines under applicable law; do not make unsupported promises about notification.
6. Recover from verified clean state, rotate exposed secrets, and validate access controls.
7. Complete a post-incident review, corrective actions, and documented closure.

The organization must approve jurisdiction-specific notification playbooks before processing personal data.

## 7. Partner and integration governance

Each partner must have a named owner, verified legal identity, service description, eligibility criteria, capacity, geographic coverage, referral response target, data-sharing purpose, permitted fields, retention, security contact, escalation route, and contract/processing terms. No connector is considered active merely because configuration values exist. Production integrations require official API documentation, authorization, sandbox testing, security review, monitoring, and an owner.

## 8. Pilot governance and go/no-go

A pilot cannot begin with real personal data until all of the following are signed off:
- Product owner and accountable service operator named.
- Data controller/processor roles and lawful basis documented.
- DPIA/legal/privacy review completed where required.
- Clinical and psychological boundaries approved by qualified professionals.
- MFA/step-up, endpoint authorization, and RLS tests pass independently.
- Independent security assessment and remediation of critical/high findings completed.
- External audit destination and retention controls verified.
- Encrypted off-site backup and witnessed restore drill pass against approved RPO/RTO.
- Incident response, on-call, support, and escalation contacts staffed.
- Partner agreements and referral capacity verified.
- Accessibility, language, offline/manual fallback, and user-support procedures tested.
- Baseline metrics, targets, stop criteria, complaint route, and independent evaluation plan approved.

Pilot scope should be limited by geography, cohort, services, and duration. Participation must be voluntary where applicable and must not affect entitlement to services. Provide a manual alternative for people unable or unwilling to use the digital service.

## 9. Operational ownership matrix

| Function | Accountable owner | Evidence required |
|---|---|---|
| Product and service outcomes | Pilot sponsor / Product Owner | Approved scope, KPIs, stop criteria |
| Data protection | Controller + DPO/privacy lead | Records of processing, DPIA, notices, retention |
| Clinical boundaries | Clinical governance lead | Approved workflows and escalation protocol |
| Identity and access | Security lead + IdP owner | MFA policy, access matrix, test evidence |
| Infrastructure and recovery | Technical operations lead | Monitoring, backup reports, restore drill, RPO/RTO |
| Incident response | Incident commander | Rota, contact tree, tabletop exercise |
| Partner network | Partnership lead | Due diligence, agreements, service capacity |
| Independent assurance | Independent assessor | Security report and closure evidence |

Names, dates, service levels, and sign-offs must be completed by the organization before pilot. Blank ownership is a release blocker.
