DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE status::text='pending_review') THEN
  RAISE EXCEPTION 'Finish pending reviews before downgrading employee learning';
 END IF;
END $$;
DROP TABLE lmsapp.employee_notification_reads;
DROP INDEX lmsapp.uq_exam_attempt_in_progress;
ALTER TABLE lmsapp.exam_attempts DROP CONSTRAINT exam_attempt_reviewer_org_fk,
 DROP COLUMN snapshot,DROP COLUMN saved_answers,DROP COLUMN deadline_at,DROP COLUMN reviewed_at,DROP COLUMN reviewer_id;
-- Enum labels are intentionally retained to avoid rebuilding referenced enums.
