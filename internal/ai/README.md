# HART-AI safety boundary and current implementation

## Implemented first slice

- Deterministic service-directory retrieval from `partners.organizations`.
- Only records with `verified_at IS NOT NULL` are returned.
- Tenant isolation is enforced by PostgreSQL RLS.
- Server-side ABAC requires an approved role and the `social_support` purpose.
- Filter values are allow-listed; results are limited to 100 and audited.
- No personal narrative, clinical data or psychological data is sent to a model provider.

API: `GET /v1/ai/navigation?service_type=social`.

This is a deterministic retrieval feature, not a generative AI assistant. It does not rank or recommend providers, assess eligibility, make referrals, or decide treatment.

## Permitted future scope

Service navigation over approved public content, OCR with human confirmation, plain-language explanation, translation and coordinator-approved referral drafts.

## Prohibited scope

Diagnosis, treatment recommendations, suicide-risk disposition, benefit eligibility decisions, veteran status verification, autonomous referral/denial, psychological profiling and case closure. Every future AI output must be labelled, traceable to approved source material, editable and human-confirmed. Never send clinical or psychological records to third-party model providers.

## Remaining implementation gates

OCR engine and document workflow, retrieval index and source versioning, language quality evaluation, model/provider governance, prompt-injection resistance, privacy review, red-team evaluation, audit/retention, and human confirmation workflow are not implemented. Keep any generative model features disabled until DPIA, vendor review, data-processing terms and red-team evaluation are approved.
