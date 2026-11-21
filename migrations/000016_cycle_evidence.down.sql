DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE workforce_step_id IS NOT NULL) THEN
  RAISE EXCEPTION 'Cycle evidence exists; use a forward migration rather than discarding its links';
 END IF;
END $$;
DROP INDEX lmsapp.idx_exam_attempt_cycle;
ALTER TABLE lmsapp.exam_attempts DROP CONSTRAINT exam_attempt_workforce_step_org_fk,DROP COLUMN workforce_step_id,DROP COLUMN cycle_attempt_number;
