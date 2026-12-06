-- Table grants of the application role for the migrations of the providers
-- and sync range. See 20261207000000_base.sql for how the files are applied.

GRANT SELECT, INSERT, UPDATE, DELETE ON balances, sync_runs TO fintrack_app;
