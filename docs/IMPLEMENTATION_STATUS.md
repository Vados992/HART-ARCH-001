# Implementation status — feature/hart-platform-completion
Added in this tranche: domain schemas for 12 module areas; initial RBAC role catalogue; PostgreSQL RLS policies for profile, recovery, social, legal, clinical and psychological tables; role-specific Ukrainian UI prototype; mobile security contract; AI safety boundary; government connector onboarding contract; production-readiness checklist; backup script.

Not complete: exhaustive ABAC policy engine; request middleware binding verified identity/tenant into PostgreSQL transaction-local context; CRUD/workflows for all modules; native mobile application; analytics pipeline; deployed AI service; official government provider adapters; managed KMS/HSM; immutable external audit sink; verified PITR; independent penetration test.

Important: the demo role selector does not grant authorization. RLS migration requires database-owner review and negative integration tests. Use synthetic data only.