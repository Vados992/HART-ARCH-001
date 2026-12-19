BEGIN;
GRANT USAGE ON SCHEMA public TO hart_runtime;
GRANT INSERT ON TABLE public.hart_users TO hart_runtime;
COMMIT;
