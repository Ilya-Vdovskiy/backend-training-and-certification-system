CREATE SCHEMA IF NOT EXISTS lmsapp;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

SET search_path TO lmsapp, public;

CREATE TABLE restaurants (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         VARCHAR(100)  NOT NULL,
    email        VARCHAR(100) NOT NULL UNIQUE CHECK (
        email ~* '^[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}$'
    ),
    city         VARCHAR(100) NOT NULL,
    street       VARCHAR(100) NOT NULL,
    house_number VARCHAR(20)  NOT NULL,
    logo_url     TEXT,
    is_active    BOOLEAN      NOT NULL DEFAULT true,
    archived_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    phone_number VARCHAR(16)           CHECK(
        phone_number ~ '^\+[1-9][0-9]{7,14}$'
        AND
        char_length(phone_number) BETWEEN 10 AND 15
    ),

    CHECK (
        is_active = false
        OR
        archived_at IS NULL
    )
);

CREATE UNIQUE INDEX uq_restaurants_email_lower ON restaurants (LOWER(email));
CREATE INDEX idx_restaurants_is_active ON restaurants (is_active);

CREATE TABLE subdivisions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID         NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    name          VARCHAR(50)  NOT NULL,
    description   VARCHAR(150),
    is_active     BOOLEAN      NOT NULL DEFAULT true,
    archived_at   TIMESTAMPTZ,

    UNIQUE (id, restaurant_id),

    CHECK (
        (is_active = true AND archived_at IS NULL) OR
        (is_active = false AND archived_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uq_subdivisions_restaurant_name_lover
    ON subdivisions (restaurant_id, LOWER(name))
    WHERE archived_at IS NULL;

CREATE INDEX idx_subdivisions_restaurant_id ON subdivisions (restaurant_id);
CREATE INDEX idx_subdivisions_is_active ON subdivisions (is_active);

CREATE TYPE user_role AS ENUM (
    'super_admin', 
    'admin', 
    'manager', 
    'employee'
);

CREATE TYPE user_status AS ENUM (
    'active', 
    'training', 
    'vacation', 
    'blocked', 
    'archived'
);

CREATE TABLE users (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID      NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    subdivision_id UUID      NOT NULL REFERENCES subdivisions(id),
    last_name      VARCHAR(50)  NOT NULL,
    first_name     VARCHAR(50)  NOT NULL,
    middle_name    VARCHAR(50),
    role           user_role    NOT NULL DEFAULT 'employee',
    status         user_status  NOT NULL DEFAULT 'training',
    position       VARCHAR(50)  NOT NULL,
    email          VARCHAR(100)  NOT NULL UNIQUE CHECK (
        email ~* '^[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}$'
    ),
    hired_at       DATE,
    avatar_url     TEXT,
    last_login     TIMESTAMPTZ,
    archived_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    phone_number   VARCHAR(16)           CHECK(
        phone_number ~ '^\+[1-9][0-9]{7,14}$'
        AND
        char_length(phone_number) BETWEEN 10 AND 15
    ),

    FOREIGN KEY (subdivision_id, restaurant_id)
        REFERENCES subdivisions(id, restaurant_id)
        ON DELETE RESTRICT,

    UNIQUE (id, restaurant_id),

    CHECK (status <> 'archived' OR archived_at IS NOT NULL),
    CHECK (status = 'archived' OR archived_at IS NULL)
);

CREATE UNIQUE INDEX uq_users_email_lower ON users (LOWER(email));
CREATE INDEX idx_users_restaurant_id ON users (restaurant_id);
CREATE INDEX idx_users_subdivision_id ON users (subdivision_id);
CREATE INDEX idx_users_role ON users (role);
CREATE INDEX idx_users_status ON users (status);

CREATE TABLE auth_details (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID         NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    login         VARCHAR(20)  NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,

    CHECK (LENGTH(TRIM(login)) >= 3),
    CHECK (LENGTH(password_hash) >= 20)
);

CREATE UNIQUE INDEX uq_auth_details_login_lower ON auth_details (LOWER(login));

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

CREATE TABLE courses (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID            NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    title         VARCHAR(100)    NOT NULL,
    description   TEXT,
    category      course_category NOT NULL DEFAULT 'additional',
    status        course_status   NOT NULL DEFAULT 'draft',
    duration      INTEGER                  CHECK (duration IS NULL OR duration > 0),
    archived_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ     NOT NULL DEFAULT NOW(),

     UNIQUE (id, restaurant_id),

    CHECK (status <> 'archived' OR archived_at IS NOT NULL),
    CHECK (status = 'archived' OR archived_at IS NULL)
);

CREATE UNIQUE INDEX uq_courses_restaurant_title_lower
    ON courses (restaurant_id, LOWER(title))
    WHERE archived_at IS NULL;

CREATE INDEX idx_courses_restaurant_id ON courses (restaurant_id);
CREATE INDEX idx_courses_status ON courses (status);
CREATE INDEX idx_courses_category ON courses (category);

CREATE TYPE media_kind AS ENUM (
    'video', 
    'image', 
    'file', 
    'audio'
);

CREATE TABLE media_assets (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id    UUID        NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    kind             media_kind  NOT NULL,
    url              TEXT        NOT NULL,
    storage_key      TEXT,
    title            VARCHAR(50),
    mime_type        VARCHAR(50),
    size_bytes       BIGINT               CHECK (size_bytes IS NULL OR size_bytes >= 0),
    poster_url       TEXT,

    UNIQUE (id, restaurant_id)
);

CREATE INDEX idx_media_assets_restaurant_id ON media_assets (restaurant_id);
CREATE INDEX idx_media_assets_kind ON media_assets (kind);
CREATE INDEX idx_media_assets_storage_key ON media_assets (storage_key);

CREATE TABLE course_modules (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID        NOT NULL,
    course_id     UUID        NOT NULL,
    title         VARCHAR(50) NOT NULL,
    description   TEXT,
    position      INTEGER     NOT NULL CHECK (position > 0),

    FOREIGN KEY (course_id, restaurant_id)
        REFERENCES courses(id, restaurant_id)
        ON DELETE CASCADE,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, course_id, restaurant_id),
    UNIQUE (course_id, position)
);

CREATE INDEX idx_course_modules_restaurant_id ON course_modules (restaurant_id);
CREATE INDEX idx_course_modules_course_id ON course_modules (course_id);

CREATE TYPE lesson_block_type AS ENUM (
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

CREATE TABLE lesson_blocks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id    UUID              NOT NULL,
    course_module_id UUID              NOT NULL,
    media_asset_id  UUID,
    block_type       lesson_block_type NOT NULL,
    position         INTEGER           NOT NULL CHECK (position > 0),
    content          JSONB             NOT NULL CHECK (
        jsonb_typeof(content) = 'object'
        AND
        content <> '{}'::jsonb
    ),

    FOREIGN KEY (course_module_id, restaurant_id)
        REFERENCES course_modules(id, restaurant_id)
        ON DELETE CASCADE,

    FOREIGN KEY (media_asset_id, restaurant_id)
        REFERENCES media_assets(id, restaurant_id)
        ON DELETE RESTRICT,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, course_module_id, restaurant_id),
    UNIQUE (course_module_id, position),

    CHECK (
        block_type NOT IN ('video', 'image', 'file') 
        OR
        media_asset_id IS NOT NULL
    )
);

CREATE INDEX idx_lesson_blocks_restaurant_id ON lesson_blocks (restaurant_id);
CREATE INDEX idx_lesson_blocks_course_module_id ON lesson_blocks (course_module_id);
CREATE INDEX idx_lesson_blocks_media_asset_id ON lesson_blocks (media_asset_id);

CREATE TYPE assignment_status AS ENUM (
    'assigned', 
    'in_progress', 
    'completed', 
    'overdue', 
    'cancelled'
);

CREATE TABLE course_assignments (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID              NOT NULL,
    course_id      UUID              NOT NULL,
    subdivision_id UUID,
    user_id        UUID,
    status         assignment_status NOT NULL DEFAULT 'assigned',
    assigned_at    TIMESTAMPTZ       NOT NULL DEFAULT NOW(),
    due_at         TIMESTAMPTZ,
    started_at     TIMESTAMPTZ,
    completed_at   TIMESTAMPTZ,

    FOREIGN KEY (course_id, restaurant_id)
        REFERENCES courses(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (subdivision_id, restaurant_id)
        REFERENCES subdivisions(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (user_id, restaurant_id)
        REFERENCES users(id, restaurant_id)
        ON DELETE RESTRICT,

    CHECK (num_nonnulls(subdivision_id, user_id) = 1),
    CHECK (started_at IS NULL OR started_at >= assigned_at),
    CHECK (completed_at IS NULL OR started_at IS NULL OR completed_at >= started_at)
);

CREATE INDEX idx_course_assignments_restaurant_id ON course_assignments (restaurant_id);
CREATE INDEX idx_course_assignments_course_id ON course_assignments (course_id);
CREATE INDEX idx_course_assignments_subdivision_id ON course_assignments (subdivision_id);
CREATE INDEX idx_course_assignments_user_id ON course_assignments (user_id);
CREATE INDEX idx_course_assignments_status ON course_assignments (status);

CREATE UNIQUE INDEX uq_course_assignments_course_subdivision_active
    ON course_assignments (course_id, subdivision_id)
    WHERE subdivision_id IS NOT NULL AND status <> 'cancelled';

CREATE UNIQUE INDEX uq_course_assignments_course_user_active
    ON course_assignments (course_id, user_id)
    WHERE user_id IS NOT NULL AND status <> 'cancelled';

CREATE TYPE progress_status AS ENUM (
    'not_started', 
    'in_progress', 
    'completed'
);

CREATE TABLE user_course_progress (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id    UUID            NOT NULL,
    user_id          UUID            NOT NULL,
    course_id        UUID            NOT NULL,
    module_id        UUID,
    lesson_block_id  UUID,
    status           progress_status NOT NULL DEFAULT 'not_started',
    progress_percent INTEGER         NOT NULL DEFAULT 0 CHECK (progress_percent BETWEEN 0 AND 100),
    started_at       TIMESTAMPTZ,
    completed_at     TIMESTAMPTZ,

    FOREIGN KEY (user_id, restaurant_id)
        REFERENCES users(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (course_id, restaurant_id)
        REFERENCES courses(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (module_id, course_id, restaurant_id)
        REFERENCES course_modules(id, course_id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (lesson_block_id, module_id, restaurant_id)
        REFERENCES lesson_blocks(id, course_module_id, restaurant_id)
        ON DELETE RESTRICT,

    CHECK (lesson_block_id IS NULL OR module_id IS NOT NULL),
    CHECK (completed_at IS NULL OR started_at IS NULL OR completed_at >= started_at),
    CHECK (
        (status = 'not_started' AND progress_percent = 0)
        OR (status = 'in_progress' AND progress_percent BETWEEN 1 AND 99)
        OR (status = 'completed' AND progress_percent = 100)
    )
);

CREATE INDEX idx_user_course_progress_restaurant_id ON user_course_progress (restaurant_id);
CREATE INDEX idx_user_course_progress_user_id ON user_course_progress (user_id);
CREATE INDEX idx_user_course_progress_course_id ON user_course_progress (course_id);
CREATE INDEX idx_user_course_progress_module_id ON user_course_progress (module_id);
CREATE INDEX idx_user_course_progress_lesson_block_id ON user_course_progress (lesson_block_id);
CREATE INDEX idx_user_course_progress_status ON user_course_progress (status);

CREATE UNIQUE INDEX uq_user_course_progress_course
    ON user_course_progress (user_id, course_id)
    WHERE module_id IS NULL AND lesson_block_id IS NULL;

CREATE UNIQUE INDEX uq_user_course_progress_module
    ON user_course_progress (user_id, course_id, module_id)
    WHERE module_id IS NOT NULL AND lesson_block_id IS NULL;

CREATE UNIQUE INDEX uq_user_course_progress_lesson_block
    ON user_course_progress (user_id, course_id, module_id, lesson_block_id)
    WHERE lesson_block_id IS NOT NULL;

CREATE TABLE exams (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id         UUID        NOT NULL,
    course_id             UUID        NOT NULL,
    title                 VARCHAR(50) NOT NULL,
    description           TEXT,
    passing_score_percent INTEGER     NOT NULL           CHECK (passing_score_percent BETWEEN 0 AND 100),
    max_attempts          INTEGER     NOT NULL DEFAULT 1 CHECK (max_attempts > 0),
    time_limit_minutes    INTEGER                        CHECK (time_limit_minutes IS NULL OR time_limit_minutes > 0),
    is_active             BOOLEAN     NOT NULL DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (course_id, restaurant_id)
        REFERENCES courses(id, restaurant_id)
        ON DELETE RESTRICT,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, course_id, restaurant_id)
);

CREATE INDEX idx_exams_restaurant_id ON exams (restaurant_id);
CREATE INDEX idx_exams_course_id ON exams (course_id);
CREATE INDEX idx_exams_is_active ON exams (is_active);

CREATE TYPE question_type AS ENUM (
    'single_choice', 
    'multiple_choice', 
    'free_text'
);

CREATE TABLE questions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID          NOT NULL,
    exam_id       UUID          NOT NULL,
    type          question_type NOT NULL DEFAULT 'free_text',
    question_text TEXT          NOT NULL,
    explanation   TEXT,
    position      INTEGER       NOT NULL CHECK (position > 0),
    points        INTEGER       NOT NULL DEFAULT 1 CHECK (points > 0),

    FOREIGN KEY (exam_id, restaurant_id)
        REFERENCES exams(id, restaurant_id)
        ON DELETE CASCADE,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, exam_id, restaurant_id),
    UNIQUE (exam_id, position)
);

CREATE INDEX idx_questions_restaurant_id ON questions (restaurant_id);
CREATE INDEX idx_questions_exam_id ON questions (exam_id);
CREATE INDEX idx_questions_type ON questions (type);

CREATE TABLE question_options (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID    NOT NULL,
    question_id   UUID    NOT NULL,
    option_text   TEXT    NOT NULL,
    position      INTEGER NOT NULL CHECK (position > 0),
    is_correct    BOOLEAN NOT NULL DEFAULT false,

    FOREIGN KEY (question_id, restaurant_id)
        REFERENCES questions(id, restaurant_id)
        ON DELETE CASCADE,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, question_id, restaurant_id),
    UNIQUE (question_id, position)
);

CREATE INDEX idx_question_options_restaurant_id ON question_options (restaurant_id);
CREATE INDEX idx_question_options_question_id ON question_options (question_id);
CREATE INDEX idx_question_options_is_correct ON question_options (is_correct);

CREATE TYPE exam_attempt_status AS ENUM (
    'in_progress', 
    'passed', 
    'failed', 
    'cancelled'
);

CREATE TABLE exam_attempts (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID                NOT NULL,
    user_id        UUID                NOT NULL,
    exam_id        UUID                NOT NULL,
    course_id      UUID                NOT NULL,
    status         exam_attempt_status NOT NULL DEFAULT 'in_progress',
    attempt_number INTEGER             NOT NULL CHECK (attempt_number > 0),
    started_at     TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
    finished_at    TIMESTAMPTZ,
    score_points   INTEGER                      CHECK (score_points IS NULL OR score_points >= 0),
    score_percent  INTEGER                      CHECK (score_percent IS NULL OR score_percent BETWEEN 0 AND 100),
    is_final       BOOLEAN             NOT NULL DEFAULT false,

    FOREIGN KEY (user_id, restaurant_id)
        REFERENCES users(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (exam_id, course_id, restaurant_id)
        REFERENCES exams(id, course_id, restaurant_id)
        ON DELETE RESTRICT,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, exam_id, restaurant_id),
    UNIQUE (id, exam_id, course_id, restaurant_id),
    UNIQUE (user_id, exam_id, attempt_number),

    CHECK (finished_at IS NULL OR finished_at >= started_at),
    CHECK (status = 'in_progress' OR finished_at IS NOT NULL)
);

CREATE INDEX idx_exam_attempts_restaurant_id ON exam_attempts (restaurant_id);
CREATE INDEX idx_exam_attempts_user_id ON exam_attempts (user_id);
CREATE INDEX idx_exam_attempts_exam_id ON exam_attempts (exam_id);
CREATE INDEX idx_exam_attempts_course_id ON exam_attempts (course_id);
CREATE INDEX idx_exam_attempts_status ON exam_attempts (status);
CREATE INDEX idx_exam_attempts_started_at ON exam_attempts (started_at);

CREATE TABLE exam_attempt_answers (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID        NOT NULL,
    attempt_id     UUID        NOT NULL,
    exam_id        UUID        NOT NULL,
    question_id    UUID        NOT NULL,
    answer_text    TEXT,
    is_correct     BOOLEAN,
    points_awarded INTEGER CHECK (
        points_awarded IS NULL 
        OR 
        points_awarded >= 0
    ),

    FOREIGN KEY (attempt_id, exam_id, restaurant_id)
        REFERENCES exam_attempts(id, exam_id, restaurant_id)
        ON DELETE CASCADE,

    FOREIGN KEY (question_id, exam_id, restaurant_id)
        REFERENCES questions(id, exam_id, restaurant_id)
        ON DELETE RESTRICT,

    UNIQUE (id, restaurant_id),
    UNIQUE (id, question_id, restaurant_id),
    UNIQUE (attempt_id, question_id)
);

CREATE INDEX idx_exam_attempt_answers_restaurant_id ON exam_attempt_answers (restaurant_id);
CREATE INDEX idx_exam_attempt_answers_attempt_id ON exam_attempt_answers (attempt_id);
CREATE INDEX idx_exam_attempt_answers_question_id ON exam_attempt_answers (question_id);

CREATE TABLE exam_attempt_answer_options (
    restaurant_id UUID NOT NULL,
    answer_id     UUID NOT NULL,
    question_id   UUID NOT NULL,
    option_id     UUID NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (answer_id, question_id, restaurant_id)
        REFERENCES exam_attempt_answers(id, question_id, restaurant_id)
        ON DELETE CASCADE,

    FOREIGN KEY (option_id, question_id, restaurant_id)
        REFERENCES question_options(id, question_id, restaurant_id)
        ON DELETE RESTRICT,

    PRIMARY KEY (answer_id, option_id)
);

CREATE INDEX idx_exam_attempt_answer_options_option_id ON exam_attempt_answer_options (option_id);
CREATE INDEX idx_exam_attempt_answer_options_question_id ON exam_attempt_answer_options (question_id);

CREATE TABLE layouts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID         NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    title         VARCHAR(50) NOT NULL,
    subtitle      VARCHAR(50),
    is_active     BOOLEAN     NOT NULL DEFAULT true,
    archived_at   TIMESTAMPTZ,

    UNIQUE (id, restaurant_id),
    CHECK (is_active = false OR archived_at IS NULL)
);

CREATE UNIQUE INDEX uq_layouts_restaurant_title_lower
    ON layouts (restaurant_id, LOWER(title))
    WHERE archived_at IS NULL;

CREATE INDEX idx_layouts_restaurant_id ON layouts (restaurant_id);
CREATE INDEX idx_layouts_is_active ON layouts (is_active);

CREATE TABLE layout_subdivisions (
    restaurant_id  UUID        NOT NULL,
    layout_id      UUID        NOT NULL,
    subdivision_id UUID        NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (layout_id, restaurant_id)
        REFERENCES layouts(id, restaurant_id)
        ON DELETE CASCADE,

    FOREIGN KEY (subdivision_id, restaurant_id)
        REFERENCES subdivisions(id, restaurant_id)
        ON DELETE RESTRICT,

    PRIMARY KEY (layout_id, subdivision_id)
);

CREATE INDEX idx_layout_subdivisions_restaurant_id ON layout_subdivisions (restaurant_id);
CREATE INDEX idx_layout_subdivisions_subdivision_id ON layout_subdivisions (subdivision_id);

CREATE TABLE dishes (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID         NOT NULL,
    layout_id      UUID         NOT NULL,
    name           VARCHAR(100) NOT NULL,
    description    TEXT,
    cooking_method TEXT,
    components     JSONB        NOT NULL CHECK (jsonb_typeof(components) IN ('array', 'object')),
    position       INTEGER      NOT NULL DEFAULT 1 CHECK (position > 0),

    FOREIGN KEY (layout_id, restaurant_id)
        REFERENCES layouts(id, restaurant_id)
        ON DELETE CASCADE,

    UNIQUE (layout_id, position)
);

CREATE INDEX idx_dishes_restaurant_id ON dishes (restaurant_id);
CREATE INDEX idx_dishes_layout_id ON dishes (layout_id);

CREATE TYPE activity_event_type AS ENUM (
    'user_created',
    'course_assigned',
    'course_started',
    'course_completed',
    'exam_started',
    'exam_completed',
    'recipe_viewed'
);

CREATE TABLE activity_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID                NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    user_id       UUID,
    course_id     UUID,
    exam_id       UUID,
    type          activity_event_type NOT NULL,
    payload       JSONB               NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
    created_at    TIMESTAMPTZ         NOT NULL DEFAULT NOW(),

    FOREIGN KEY (user_id, restaurant_id)
        REFERENCES users(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (course_id, restaurant_id)
        REFERENCES courses(id, restaurant_id)
        ON DELETE RESTRICT,

    FOREIGN KEY (exam_id, restaurant_id)
        REFERENCES exams(id, restaurant_id)
        ON DELETE RESTRICT
);

CREATE INDEX idx_activity_events_restaurant_id ON activity_events (restaurant_id);
CREATE INDEX idx_activity_events_user_id ON activity_events (user_id);
CREATE INDEX idx_activity_events_course_id ON activity_events (course_id);
CREATE INDEX idx_activity_events_exam_id ON activity_events (exam_id);
CREATE INDEX idx_activity_events_type ON activity_events (type);
CREATE INDEX idx_activity_events_created_at ON activity_events (created_at);

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_restaurants_updated_at
BEFORE UPDATE ON restaurants
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_users_updated_at
BEFORE UPDATE ON users
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_courses_updated_at
BEFORE UPDATE ON courses
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_exams_updated_at
BEFORE UPDATE ON exams
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
