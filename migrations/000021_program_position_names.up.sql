-- NULL keeps the original affiliations for programs created by old releases.
-- An empty array keeps a program open to all employees in its scope.
ALTER TABLE lmsapp.learning_programs
    ADD COLUMN position_names TEXT[],
    ADD CONSTRAINT program_position_names_valid CHECK (
        cardinality(position_names) <= 100 AND array_position(position_names, NULL) IS NULL
    );
