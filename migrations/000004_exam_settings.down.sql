UPDATE lmsapp.exams SET max_attempts = 1 WHERE max_attempts IS NULL;

ALTER TABLE lmsapp.exams
    ALTER COLUMN max_attempts SET DEFAULT 1,
    ALTER COLUMN max_attempts SET NOT NULL,
    DROP COLUMN shuffle_questions,
    DROP COLUMN shuffle_options;
