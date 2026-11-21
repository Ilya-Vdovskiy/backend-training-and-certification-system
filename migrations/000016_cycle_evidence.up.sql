ALTER TABLE lmsapp.exam_attempts
 ADD COLUMN workforce_step_id UUID,
 ADD COLUMN cycle_attempt_number INTEGER CHECK(cycle_attempt_number>0),
 ADD CONSTRAINT exam_attempt_workforce_step_org_fk FOREIGN KEY(workforce_step_id,organization_id) REFERENCES lmsapp.workforce_enrollment_steps(id,organization_id);
CREATE INDEX idx_exam_attempt_cycle ON lmsapp.exam_attempts(organization_id,user_id,exam_id,started_at DESC);
