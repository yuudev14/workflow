-- The agent gets its own role and database, so it can never read the YTSoar tables.
-- Postgres runs this only on an empty volume. For an existing volume, run `make agent-db` once.
CREATE ROLE ytsoar_agent LOGIN PASSWORD 'password';
CREATE DATABASE ytsoar_agent OWNER ytsoar_agent;
REVOKE CONNECT ON DATABASE ytsoar FROM PUBLIC;
