SET search_path TO lmsapp, public;

DROP TRIGGER IF EXISTS trg_restaurants_updated_at ON restaurants;
DROP TRIGGER IF EXISTS trg_users_updated_at ON users;
DROP TRIGGER IF EXISTS trg_courses_updated_at ON courses;
DROP TRIGGER IF EXISTS trg_exams_updated_at ON exams;

DROP FUNCTION IF EXISTS set_updated_at();

DROP TABLE IF EXISTS activity_events;

DROP TABLE IF EXISTS dishes;
DROP TABLE IF EXISTS layout_subdivisions;
DROP TABLE IF EXISTS layouts;

DROP TABLE IF EXISTS exam_attempt_answer_options;
DROP TABLE IF EXISTS exam_attempt_answers;
DROP TABLE IF EXISTS exam_attempts;

DROP TABLE IF EXISTS question_options;
DROP TABLE IF EXISTS questions;
DROP TABLE IF EXISTS exams;

DROP TABLE IF EXISTS user_course_progress;

DROP TABLE IF EXISTS course_assigments;
DROP TABLE IF EXISTS course_assignments;

DROP TABLE IF EXISTS lesson_blocks;
DROP TABLE IF EXISTS course_modules;
DROP TABLE IF EXISTS media_assets;

DROP TABLE IF EXISTS courses;
DROP TABLE IF EXISTS auth_details;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS subdivisions;
DROP TABLE IF EXISTS restaurants;

DROP TYPE IF EXISTS activity_event_type;
DROP TYPE IF EXISTS exam_attempt_status;
DROP TYPE IF EXISTS question_type;
DROP TYPE IF EXISTS progress_status;
DROP TYPE IF EXISTS assignment_status;
DROP TYPE IF EXISTS lesson_block_type;
DROP TYPE IF EXISTS media_kind;
DROP TYPE IF EXISTS course_status;
DROP TYPE IF EXISTS course_category;
DROP TYPE IF EXISTS user_status;
DROP TYPE IF EXISTS user_role;

DROP SCHEMA IF EXISTS lmsapp RESTRICT;