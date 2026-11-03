DROP INDEX IF EXISTS lmsapp.uq_course_assignments_course_organization_active;

DELETE FROM lmsapp.course_assignments
WHERE subdivision_id IS NULL AND user_id IS NULL;

ALTER TABLE lmsapp.course_assignments
    DROP CONSTRAINT IF EXISTS course_assignments_single_target;

ALTER TABLE lmsapp.course_assignments
    ADD CONSTRAINT course_assignments_single_target
    CHECK (num_nonnulls(subdivision_id, user_id) = 1);
