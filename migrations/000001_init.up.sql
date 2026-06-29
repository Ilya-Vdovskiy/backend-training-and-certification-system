CREATE SCHEMA lmsapp

CREATE TYPE full_address AS (
    city         VARCHAR(20) NOT NULL,
    street       VARCHAR(25) NOT NULL,
    house_number VARCHAR(10) NOT NULL
);

CREATE TABLE lmsapp.restaurants (
    id           SERIAL                PRIMARY KEY,
    name         VARCHAR(50)  NOT NULL,
    address      full_address NOT NULL,
    logo_url     TEXT,
    is_active    BOOLEAN      NOT NULL DEFAULT true,
    created_at   TIMESTAMPZ   NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPZ,
    phone_number VARCHAR(15)           CHECK(
        phone_number ~ '^\+[0-9]+$'
        AND
        char_length(phone_number) BETWEEN 10 AND 15
    )
);

CREATE TABLE lmsapp.subdivisions (
    id            SERIAL                PRIMARY KEY,
    restaurant_id INTEGER      NOT NULL REFERENCES lmsapp.restaurants(id),
    name          VARCHAR(50)  NOT NULL,
    description   VARCHAR(150),
    is_active     BOOLEAN      NOT NULL DEFAULT true
);

CREATE TYPE full_name AS (
    last_name      VARCHAR(25) NOT NULL,
    first_name     VARCHAR(25) NOT NULL,
    middle_name    VARCHAR(25),
);

CREATE TYPE user_role AS ENUM (
    'super_admin', 
    'admin', 
    'manager', 
    'emploee'
);

CREATE TYPE user_status AS ENUM (
    'active', 
    'training', 
    'vacation', 
    'blocked', 
    'archived'
);

CREATE TABLE lmsapp.users (
    id             SERIAL               PRIMARY KEY,
    restaurant_id  INTEGER     NOT NULL REFERENCES lmsapp.restaurants(id),
    subdivision_id INTEGER     NOT NULL REFERENCES lmsapp.subdivisions(id),
    full_name      full_name   NOT NULL,
    role           user_role   NOT NULL DEFAULT 'emploee',
    status         user_status NOT NULL DEFAULT 'training',
    position       VARCHAR(50) NOT NULL, 
    is_active      BOOLEAN     NOT NULL DEFAULT true,
    email          VARCHAR(30) NOT NULL,
    hired_at       DATE,
    avatar_url     TEXT,
    last_login     TIMESTAMPZ,
    created_at     TIMESTAMPZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPZ,
    phone_number   VARCHAR(15)          CHECK(
        phone_number ~ '^\+[0-9]+$'
        AND
        char_length(phone_number) BETWEEN 10 AND 15
    )
);

CREATE TABLE lmsapp.auth_details (
    id            SERIAL                PRIMARY KEY,
    user_id       INTEGER      NOT NULL REFERENCES lmsapp.users(id),
    login         VARCHAR(20)  NOT NULL,
    password_hash VARCHAR(255) NOT NULL 
);

CREATE TYPE course_category AS ENUM (
    'mandatory', 
    'urgent', 
    'additional'
);

CREATE TYPE course_status AS ENUM (
    'draft', 
    'published', 
    'archived'
);

