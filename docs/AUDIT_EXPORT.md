# Independent audit export

The audit exporter polls audit_outbox, sends batches to an independently administered HTTPS SIEM/WORM endpoint, signs the exact JSON request body with HMAC-SHA256 in the X-HART-Signature header, and marks events exported only after a 2xx response.

Required environment:
- DATABASE_URL: restricted runtime database account.
- AUDIT_SINK_URL: HTTPS endpoint controlled separately from HART.
- AUDIT_SINK_HMAC_SECRET: random secret shared with the receiver, stored in a secret manager.

The receiving system must verify the signature in constant time, enforce TLS, reject replayed event IDs, retain immutable records and return 2xx only after durable receipt. This exporter is a delivery mechanism, not proof of independent audit certification. The local database administrator can still alter the outbox; production requires external append-only retention and alerting for delivery gaps.
