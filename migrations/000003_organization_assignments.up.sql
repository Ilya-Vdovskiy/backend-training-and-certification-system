-- A null subdivision and user means the course targets the whole organization.
DO $$
DECLARE constraint_name text;
BEGIN
    SELECT conname INTO constraint_name
    FROM pg_constraint
    WHERE conrelid = 'lmsapp.course_assignments'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) LIKE '%num_nonnulls(subdivision_id, user_id) = 1%';
    IF constraint_name IS NOT NULL THEN
        EXECUTE format('ALTER TABLE lmsapp.course_assignments DROP CONSTRAINT %I', constraint_name);
    END IF;
END $$;

ALTER TABLE lmsapp.course_assignments
    ADD CONSTRAINT course_assignments_single_target
    CHECK (num_nonnulls(subdivision_id, user_id) <= 1);

CREATE UNIQUE INDEX uq_course_assignments_course_organization_active
    ON lmsapp.course_assignments (restaurant_id, course_id)
    WHERE subdivision_id IS NULL AND user_id IS NULL AND status <> 'cancelled';
