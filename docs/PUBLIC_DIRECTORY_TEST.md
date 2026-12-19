# Public directory verification • 19 December 2026

This test exercises public institution names in a disposable PostgreSQL 16 database. It never imports people, phone numbers, emails, addresses, case files or provider credentials. Only the institution names and source identifiers are factual. Categories are test mappings. Listing in a source does not establish a HART partnership, ongoing service availability, approval or eligibility.

## Sample

[ua_institutions.tsv](../internal/httpapi/testdata/ua_institutions.tsv) has four columns in the order source, source reference, test category and institution name. No production seed step reads this file.

- **mva** — 20 host institutions from the [Ministry of Veterans Affairs of Ukraine](https://mva.gov.ua/veteranam/tsentri-veteranskogo-rozvitku). The source reference is the published row number. The test category is education.
- **bpd** — five interregional centers from the [Ukrainian free legal aid directory](https://legalaid.gov.ua/tsentry/). The source reference is the regional heading prefix. The test category is legal.

The fixture SHA-256 is `8753d6be48bac77f91aaefe405b98ac00da9efeccbf7c5160d4ab6e5e5e8bbcb`. This is a fixed sample. Recheck the sources before refreshing it.

## Reproduce

Follow the [verification runbook](TECHNICAL_VERIFICATION_RUNBOOK.md) to create isolated roles and set all three test database URLs. The ordinary integration test includes the directory and referral workflow. For the extra concurrent workload run the following command at the repository root with Go 1.23.

```bash
HART_TEST_DIRECTORY_LOAD=1 go test -race -v -count=1 -parallel=8 \
  -run '^TestRecoveryPlanWorkflowIsTenantScoped$/^PublicUkrainianDirectory$' ./internal/httpapi
```

Check for PASS on the named subtest and eight readers. Missing test database variables cause a skip. The two test tenants, verifier approvals, user identities, simulated identity provider, consent and withdrawal events are synthetic. Test requests exercise the HTTP handlers in process and the actual restricted PostgreSQL login. No external delivery occurs.

## Local results

- All 25 entries were hidden before simulated approval, then matched by ID, name and service category through both directory routes. The second tenant saw no entries.
- All 25 internal referrals were created, matched and withdrawn. All 25 attempts by the unrelated tenant to reference those organizations returned HTTP 404.
- Eight concurrent readers completed 1,000 checked requests across two tenants and two endpoints. The 500 permitted responses had the expected entries. The 500 other-tenant responses had empty lists. No mismatches or race detector findings occurred in this run.
- A separate database restored all 33 migrations. The original tenant's 25 approved organization rows and all 27 referral rows (including two earlier synthetic controls) matched the source row for row. The workflow passed again on the restored database.

The results do not measure production capacity, availability, real user authentication, government API access or the handling of personal records.

## Branch selection

The pilot branch descends from both feature/hart-platform-completion (207bf74) and audit/hart-security-hardening (cbdf40c). From feat/hart-platform-foundation (4d25fbe) only the [onboarding](CONNECTOR_ONBOARDING.md) and [operating controls](OPERATIONS.md) are carried over. That alternative implementation conflicts in six files, has a different second migration, and expects a separate audit_outbox. Its old clients, clinical handlers, bootstrap and exporter are excluded. External audit delivery remains a deployment prerequisite.
