# Backup and restore operations

The script creates a custom-format PostgreSQL dump and validates its archive directory. It retains 30 days locally. This is not sufficient disaster recovery by itself.

Production requirements: encrypt backups using KMS-managed envelope encryption before off-site transfer; replicate to a separate account/region with immutable retention; keep database credentials and encryption keys separate from backup storage; run scheduled isolated restores; verify row counts, constraints, application startup and RPO/RTO; record restore evidence. Never restore production veteran data into development or test.
