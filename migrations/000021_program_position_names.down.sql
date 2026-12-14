DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM lmsapp.learning_programs p
        WHERE p.position_names IS NOT NULL AND (
            cardinality(p.position_names) > 0 OR
            EXISTS (SELECT 1 FROM lmsapp.program_positions pp WHERE pp.program_id = p.id)
        )
    ) THEN
        RAISE EXCEPTION 'Cannot revert without changing the audience of programs configured by position name';
    END IF;
END $$;

ALTER TABLE lmsapp.learning_programs DROP COLUMN position_names;
