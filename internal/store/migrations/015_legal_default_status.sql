BEGIN;
UPDATE legal.matters SET status='submitted' WHERE status='open';
ALTER TABLE legal.matters ALTER COLUMN status SET DEFAULT 'submitted';
COMMIT;
