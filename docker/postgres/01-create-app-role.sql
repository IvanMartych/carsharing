\set ON_ERROR_STOP on
\getenv app_user APP_DB_USER
\getenv app_password APP_DB_PASSWORD
\getenv database_name POSTGRES_DB

-- Выполняется владельцем начального кластера только при создании пустого тома.
-- Значения подставляются средствами psql как идентификаторы и строковые литералы.
CREATE ROLE :"app_user"
    LOGIN
    PASSWORD :'app_password'
    NOSUPERUSER
    NOCREATEDB
    NOCREATEROLE
    NOREPLICATION;

REVOKE ALL ON DATABASE :"database_name" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"database_name" TO :"app_user";

REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO :"app_user";

ALTER ROLE :"app_user" SET timezone TO 'UTC';

-- Предметные таблицы, роль миграций и права на конкретные объекты появятся на этапе 3.
