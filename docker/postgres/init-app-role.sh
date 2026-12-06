#!/bin/sh
# Creates the restricted role the api connects as. It cannot bypass row level
# security and owns nothing. Runs once, when the data directory is empty.
set -eu

: "${APP_DB_PASSWORD:?APP_DB_PASSWORD must be set (see .env.example)}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
	-v app_password="$APP_DB_PASSWORD" <<-'SQL'
	CREATE ROLE fintrack_app LOGIN PASSWORD :'app_password' NOSUPERUSER NOBYPASSRLS;
	GRANT USAGE ON SCHEMA public TO fintrack_app;
SQL
