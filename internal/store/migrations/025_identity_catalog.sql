BEGIN;
INSERT INTO authz.roles(code,description) VALUES
 ('veteran','Veteran self-service'),('coordinator','Case coordinator'),
 ('social_worker','Assigned social worker'),('legal_advisor','Assigned legal adviser'),
 ('clinician','Clinical professional'),('psychologist','Psychological professional'),
 ('employer_partner','Employment partner'),('admin','Tenant administrator'),
 ('auditor','Tenant auditor'),('analytics_service','Analytics service')
ON CONFLICT(code) DO NOTHING;
COMMIT;
