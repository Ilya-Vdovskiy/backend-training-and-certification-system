ALTER TABLE lmsapp.exams
    ALTER COLUMN max_attempts DROP NOT NULL,
    ALTER COLUMN max_attempts DROP DEFAULT,
    ADD COLUMN shuffle_questions BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN shuffle_options BOOLEAN NOT NULL DEFAULT false;
