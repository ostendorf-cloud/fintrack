-- Table grants of the application role for the migrations of the backend
-- foundation range.
--
-- One file per area, named after the first version of its reserved migration
-- range, so two branches never edit the same lines. The compose service
-- grant-app-role applies the files in name order. A real deployment applies
-- them the same way.

GRANT SELECT, INSERT ON tenants TO fintrack_app;
GRANT SELECT, INSERT ON users TO fintrack_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON provider_connections, accounts, categories, projects, rules, transactions TO fintrack_app;
