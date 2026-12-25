-- SPDX-License-Identifier: Elastic-2.0
--
-- For local use only: the role of the server, with a password that every checkout knows. Compose
-- runs this file when it creates the volume of PostgreSQL, and the tests run it on the database
-- they use. An operator creates the role with a password of its own, see the operations page of
-- the documentation. The owner of the tables is the user that runs the migration.

-- The role of the requests and of the jobs. It owns nothing and row-level security binds it.
DO $$
BEGIN
    CREATE ROLE fintrack_app LOGIN PASSWORD 'fintrack_app' NOSUPERUSER NOBYPASSRLS;
EXCEPTION
    -- Two test binaries may create it at the same time on a server they share.
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;
