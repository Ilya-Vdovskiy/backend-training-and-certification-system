ALTER TABLE lmsapp.course_assignments
 DROP CONSTRAINT assignment_deleted_only_when_cancelled,
 DROP COLUMN deleted_at;
