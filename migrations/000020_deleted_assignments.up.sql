ALTER TABLE lmsapp.course_assignments
 ADD COLUMN deleted_at TIMESTAMPTZ,
 ADD CONSTRAINT assignment_deleted_only_when_cancelled CHECK (deleted_at IS NULL OR status='cancelled');
