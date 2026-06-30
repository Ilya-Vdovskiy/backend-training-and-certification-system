CREATE SCHEMA lmsapp

CREATE TYPE lmsapp.full_address AS (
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
    updated_at   TIMESTAMPZ   NOT NULL DEFAULT NOW(),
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

CREATE TYPE lmsapp.full_name AS (
    last_name      VARCHAR(25) NOT NULL,
    first_name     VARCHAR(25) NOT NULL,
    middle_name    VARCHAR(25),
);

CREATE TYPE lmsapp.user_role AS ENUM (
    'super_admin', 
    'admin', 
    'manager', 
    'emploee'
);

CREATE TYPE lmsapp.user_status AS ENUM (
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
    email          VARCHAR(30) NOT NULL,
    hired_at       DATE,
    avatar_url     TEXT,
    last_login     TIMESTAMPZ,
    created_at     TIMESTAMPZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPZ  NOT NULL DEFAULT NOW(),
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

CREATE TYPE lmsapp.course_category AS ENUM (
    'mandatory', 
    'urgent', 
    'additional'
);

CREATE TYPE lmsapp.course_status AS ENUM (
    'draft', 
    'published', 
    'archived'
);

CREATE TABLE lmsapp.courses (
    id           SERIAL                   PRIMARY KEY,
    restauant_id INTEGER         NOT NULL REFERENCES lmsapp.restaurants(id),
    title        VARCHAR(60)     NOT NULL,
    description  TEXT,
    category     course_category NOT NULL DEFAULT 'additional',
    status       course_status   NOT NULL DEFAULT 'draft',
    duration     INTEGER                  CHECK (duration IS NULL OR duration > 0),
    created_at   TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

CREATE TYPE lmsapp.media_kind AS ENUM ('video', 'image', 'file', 'audio');

CREATE TABLE lmsapp.media_assets (
    id               SERIAL               PRIMARY KEY,
    restaurant_id    INTEGER     NOT NULL REFERENCES lmsapp.restaurants(id),
    kind             media_kind  NOT NULL,
    url              TEXT        NOT NULL,
    storage_key      TEXT,
    title            VARCHAR(50),
    mime_type        VARCHAR(50),
    size_bytes       BIGINT               CHECK (size_bytes IS NULL OR size_bytes >= 0),
    poster_url       TEXT
);

CREATE TABLE lmsapp.course_module (
    id SERIAL PRIMARY KEY,
    course_id INTEGER NOT NULL REFERENCES lmsapp.courses(id),
    title VARCHAR(50) NOT NULL,
    description TEXT,
    position INTEGER NOT NULL CHECK (postion > 0),
);

CREATE TYPE lmsapp.lesson_block_type AS ENUM (
    'text',
    'video',
    'image',
    'file',
    'list',
    'checklist',
    'quote',
    'warning',
    'recipe'
);

CREATE TABLE lmsapp.lesson_blocks (
    id               SERIAL                     PRIMARY KEY,
    course_module_id INTEGER           NOT NULL REFERENCES lmsapp.course_module(id),
    media_assets_id  INTEGER           NOT NULL REFERENCES lmsapp.media_assets(id),
    block_type       lesson_block_type NOT NULL,
    position         INTEGER           NOT NULL CHECK (position > 0),
    content          JSONB             NOT NULL CHECK (
        jsonb_typeof(content) = 'object'
        AND
        content <> '{}'::jsonb
    )
);

CREATE TYPE lmsapp.assignment_status AS ENUM ('assigned', 'in_progress', 'completed', 'overdue', 'cancelled');

CREATE TABLE lmsapp.course_assigment (
    id             SERIAL                     PRIMARY KEY,
    course_id      INTEGER           NOT NULL REFERENCES lmsapp.courses(id),
    subdivision_id INTEGER           NOT NULL REFERENCES lmsapp.subdivisions(id),
    user_id        INTEGER           NOT NULL REFERENCES lmsapp.user(id),
    status         assignment_status NOT NULL DEFAULT 'assigned',
    due_at         TIMESTAMPTZ,
    completed_at   TIMESTAMPTZ,
    CHECK (num_nonnulls(subdivision_id, user_id) = 1)
);

CREATE TYPE lmsapp.progress_status AS ENUM ('not_started', 'in_progress', 'completed');

CREATE TABLE lmsapp.user_course_progress (
    id               SERIAL                   PRIMARY KEY,
    user_id          INTEGER         NOT NULL REFERENCES lmsapp.users(id),
    course_id        INTEGER         NOT NULL REFERENCES lmsapp.courses(id),
    module_id        INTEGER                  REFERENCES lmsapp.course_modules(id),
    lesson_block_id  INTEGER                  REFERENCES lmsapp.lesson_blocks(id),
    status           progress_status NOT NULL DEFAULT 'not_started',
    progress_percent INTEGER         NOT NULL DEFAULT 0 CHECK (progress_percent BETWEEN 0 AND 100),
    started_at       TIMESTAMPTZ,
    completed_at     TIMESTAMPTZ
);

CREATE TABLE lmsapp.exams (
    id                    SERIAL               PRIMARY KEY,
    course_id             INTEGER              REFERENCES courses(id),
    title                 VARCHAR(50) NOT NULL,
    description           TEXT,
    passing_score_percent INTEGER     NOT NULL           CHECK (passing_score_percent BETWEEN 0 AND 100),
    max_attempts          INTEGER     NOT NULL DEFAULT 1 CHECK (max_attempts IS 1 OR max_attempts > 1),
    time_limit_minutes    INTEGER                        CHECK (time_limit_minutes IS NULL OR time_limit_minutes > 0),
    is_active             BOOLEAN     NOT NULL DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TYPE lmsapp.question_type AS ENUM ('single_choice', 'multiple_choice', 'free_text');

CREATE TABLE lmsapp.questions (
    id            SERIAL                 PRIMARY KEY,
    exam_id       INTEGER       NOT NULL REFERENCES lmsapp.exams(id),
    type          question_type NOT NULL DEFAULT 'free_text',
    question_text TEXT          NOT NULL,
    explanation   TEXT,
    position      INTEGER       NOT NULL CHECK (position > 0),
    points        INTEGER       NOT NULL DEFAULT 1 CHECK (points > 0)
);

CREATE TABLE lmsapp.question_options (
    id          SERIAL           PRIMARY KEY,
    question_id INTEGER NOT NULL REFERENCES lmsapp.questions(id),
    option_text TEXT    NOT NULL,
    position    INTEGER NOT NULL CHECK (position > 0),
    is_correct  BOOLEAN NOT NULL DEFAULT false
);

CREATE TYPE lmsapp.exam_attempt_status AS ENUM ('in_progress', 'passed', 'failed', 'cancelled');

CREATE TABLE lmsapp.exam_attempts (
    id             SERIAL                       PRIMARY KEY,
    user_id        INTEGER             NOT NULL REFERENCES lmsapp.users(id),
    exam_id        INTEGER             NOT NULL REFERENCES lmsapp.exams(id),
    status         exam_attempt_status NOT NULL DEFAULT 'in_progress',
    attempt_number INTEGER             NOT NULL CHECK (attempt_number > 0),
    started_at     TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
    finished_at    TIMESTAMPTZ,
    score_points   INTEGER                      CHECK (score_points IS NULL OR score_points >= 0),
    score_percent  INTEGER                      CHECK (score_percent IS NULL OR score_percent BETWEEN 0 AND 100),
    is_final       BOOLEAN             NOT NULL DEFAULT false
);

CREATE TABLE lmsapp.exam_attempt_answers (
    id                 SERIAL           PRIMARY KEY,
    attempt_id         INTEGER NOT NULL REFERENCES lmsapp.exam_attempts(id),
    question_id        INTEGER NOT NULL REFERENCES lmsapp.questions(id),
    selected_option_id INTEGER          REFERENCES lmsapp.question_options(id),
    answer_text        TEXT,
    is_correct         BOOLEAN,
    points_awarded     INTEGER          CHECK (points_awarded IS NULL OR points_awarded >= 0)
);

CREATE TABLE lmsapp.layouts (
    id            SERIAL               PRIMARY KEY,
    restaurant_id INTEGER     NOT NULL REFERENCES lmsapp.restaurants(id),
    title         VARCHAR(50) NOT NULL,
    subtitle      VARCHAR(50),
    is_active     BOOLEAN     NOT NULL DEFAULT true
);

CREATE TABLE lmsapp.layout_subdivisions (
    layout_id      INTEGER     NOT NULL REFERENCES lmsapp.layouts(id),
    subdivision_id INTEGER     NOT NULL REFERENCES lmsapp.subdivisions(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (layout_id, subdivision_id)
);

CREATE TABLE lmsapp.dishes (
    id             SERIAL                PRIMARY KEY,
    layout_id      INTEGER      NOT NULL REFERENCES lmsapp.layouts(id),
    name           VARCHAR(100) NOT NULL,
    description    TEXT,
    cooking_method TEXT,
    components     JSONB        NOT NULL CHECK (jsonb_typeof(components) IN ('array', 'object'))
);

CREATE TYPE activity_event_type AS ENUM (
    'user_created',
    'course_assigned',
    'course_started',
    'course_completed',
    'exam_started',
    'exam_completed',
    'recipe_viewed'
);

CREATE TABLE lmsapp.activity_events (
    id            SERIAL                       PRIMARY KEY,
    restaurant_id INTEGER             NOT NULL REFERENCES lmsapp.restaurants(id),
    user_id       INTEGER                      REFERENCES lmsapp.users(id),
    course_id     INTEGER                      REFERENCES lmsapp.courses(id),
    exam_id       INTEGER                      REFERENCES lmsapp.exams(id),
    type          activity_event_type NOT NULL,
    payload       JSONB               NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
    created_at    TIMESTAMPTZ         NOT NULL DEFAULT NOW()
);
