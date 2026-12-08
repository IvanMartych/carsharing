\set ON_ERROR_STOP on
\getenv app_user APP_DB_USER
\getenv migration_user MIGRATION_USER
\getenv migration_password MIGRATION_PASSWORD
\getenv database_name POSTGRES_DB

-- Этот файл можно повторно выполнить для тома, созданного на этапе 2.
SELECT :'app_user' <> :'migration_user'
    AND :'app_user' NOT IN ('carsharing_owner', 'carsharing_runtime', 'carsharing_admin')
    AND :'migration_user' NOT IN ('carsharing_owner', 'carsharing_runtime', 'carsharing_admin')
    AS valid_role_names
\gset
\if :valid_role_names
\else
    \echo 'Application and migration logins must differ from each other and from internal roles'
    \quit 1
\endif

SELECT 'CREATE ROLE carsharing_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'carsharing_owner')
\gexec

SELECT 'CREATE ROLE carsharing_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'carsharing_runtime')
\gexec

SELECT format(
    'CREATE ROLE %I LOGIN PASSWORD %L NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION',
    :'migration_user', :'migration_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'migration_user')
\gexec

GRANT carsharing_owner TO :"migration_user";
GRANT carsharing_runtime TO :"app_user";
GRANT CONNECT ON DATABASE :"database_name" TO :"migration_user", carsharing_owner, carsharing_runtime;
-- Требуется владельцу SECURITY DEFINER для REFRESH CONCURRENTLY; приложению TEMP не выдаётся.
GRANT TEMPORARY ON DATABASE :"database_name" TO carsharing_owner;

REVOKE ALL ON SCHEMA public FROM PUBLIC;
ALTER SCHEMA public OWNER TO carsharing_owner;
GRANT USAGE ON SCHEMA public TO carsharing_runtime;

-- Расширение устанавливается администратором, а не выдачей SUPERUSER роли миграций.
CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;
