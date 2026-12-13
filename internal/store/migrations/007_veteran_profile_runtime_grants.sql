BEGIN;
GRANT USAGE ON SCHEMA veteran TO hart_runtime;
GRANT SELECT,INSERT,UPDATE ON TABLE veteran.profiles TO hart_runtime;
COMMIT;
