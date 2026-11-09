-- Restore the course-only model; standalone content must be removed explicitly
-- before downgrading, so a downgrade cannot silently discard customer data.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE exam_id IS NOT NULL) OR EXISTS(SELECT 1 FROM lmsapp.exams WHERE course_id IS NULL) THEN
 RAISE EXCEPTION 'Remove standalone exams and exam assignments before downgrading';
 END IF;
END $$;
DROP TRIGGER trg_exam_attempt_course ON lmsapp.exam_attempts;
DROP FUNCTION lmsapp.ensure_exam_attempt_course();
DROP INDEX lmsapp.uq_assignments_exam_org_active;
DROP INDEX lmsapp.uq_assignments_exam_subdivision_active;
DROP INDEX lmsapp.uq_assignments_exam_user_active;
ALTER TABLE lmsapp.course_assignments DROP CONSTRAINT assignment_exam_org_fk, DROP CONSTRAINT assignment_content_one, DROP COLUMN exam_id, ALTER COLUMN course_id SET NOT NULL;
ALTER TABLE lmsapp.exam_attempts DROP CONSTRAINT exam_attempts_exam_org_fk, ALTER COLUMN course_id SET NOT NULL;
ALTER TABLE lmsapp.exams ALTER COLUMN course_id SET NOT NULL;
DROP INDEX lmsapp.uq_media_assets_storage_key;
ALTER TABLE lmsapp.media_assets DROP COLUMN original_filename, DROP COLUMN subdivision_ids;
DROP TABLE lmsapp.exam_subdivisions;
DROP TABLE lmsapp.course_subdivisions;
