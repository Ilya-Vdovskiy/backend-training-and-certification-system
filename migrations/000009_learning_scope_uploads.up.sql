CREATE TABLE lmsapp.course_subdivisions (
 organization_id UUID NOT NULL,
 course_id UUID NOT NULL,
 subdivision_id UUID NOT NULL,
 PRIMARY KEY(course_id,subdivision_id),
 FOREIGN KEY(course_id,organization_id) REFERENCES lmsapp.courses(id,organization_id) ON DELETE CASCADE,
 FOREIGN KEY(subdivision_id,organization_id) REFERENCES lmsapp.subdivisions(id,organization_id) ON DELETE RESTRICT
);
CREATE INDEX idx_course_subdivisions_org_subdivision ON lmsapp.course_subdivisions(organization_id,subdivision_id);
CREATE TABLE lmsapp.exam_subdivisions (
 organization_id UUID NOT NULL,
 exam_id UUID NOT NULL,
 subdivision_id UUID NOT NULL,
 PRIMARY KEY(exam_id,subdivision_id),
 FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id) ON DELETE CASCADE,
 FOREIGN KEY(subdivision_id,organization_id) REFERENCES lmsapp.subdivisions(id,organization_id) ON DELETE RESTRICT
);
CREATE INDEX idx_exam_subdivisions_org_subdivision ON lmsapp.exam_subdivisions(organization_id,subdivision_id);
ALTER TABLE lmsapp.media_assets ADD COLUMN subdivision_ids UUID[] NOT NULL DEFAULT '{}';
ALTER TABLE lmsapp.media_assets ADD COLUMN original_filename VARCHAR(255);
ALTER TABLE lmsapp.media_assets ALTER COLUMN mime_type TYPE VARCHAR(100);
CREATE UNIQUE INDEX uq_media_assets_storage_key ON lmsapp.media_assets(storage_key) WHERE storage_key IS NOT NULL;
ALTER TABLE lmsapp.exams ALTER COLUMN course_id DROP NOT NULL;
ALTER TABLE lmsapp.exam_attempts ALTER COLUMN course_id DROP NOT NULL;
ALTER TABLE lmsapp.exam_attempts ADD CONSTRAINT exam_attempts_exam_org_fk FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id) ON DELETE RESTRICT;
ALTER TABLE lmsapp.course_assignments ALTER COLUMN course_id DROP NOT NULL;
ALTER TABLE lmsapp.course_assignments ADD COLUMN exam_id UUID;
ALTER TABLE lmsapp.course_assignments ADD CONSTRAINT assignment_content_one CHECK (num_nonnulls(course_id,exam_id)=1);
ALTER TABLE lmsapp.course_assignments ADD CONSTRAINT assignment_exam_org_fk FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id) ON DELETE RESTRICT;
CREATE UNIQUE INDEX uq_assignments_exam_user_active ON lmsapp.course_assignments(exam_id,user_id) WHERE user_id IS NOT NULL AND status<>'cancelled';
CREATE UNIQUE INDEX uq_assignments_exam_subdivision_active ON lmsapp.course_assignments(exam_id,subdivision_id) WHERE subdivision_id IS NOT NULL AND status<>'cancelled';
CREATE UNIQUE INDEX uq_assignments_exam_org_active ON lmsapp.course_assignments(organization_id,exam_id) WHERE user_id IS NULL AND subdivision_id IS NULL AND status<>'cancelled';
UPDATE lmsapp.exams SET shuffle_options=false;

-- PostgreSQL composite foreign keys skip rows containing NULL. Keep the exam
-- relation and its optional course consistent for standalone and linked tests.
CREATE FUNCTION lmsapp.ensure_exam_attempt_course() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM lmsapp.exams e WHERE e.id=NEW.exam_id AND e.organization_id=NEW.organization_id AND e.course_id IS NOT DISTINCT FROM NEW.course_id) THEN
  RAISE EXCEPTION 'exam attempt course does not match exam' USING ERRCODE='23503';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER trg_exam_attempt_course BEFORE INSERT OR UPDATE OF exam_id,organization_id,course_id ON lmsapp.exam_attempts FOR EACH ROW EXECUTE FUNCTION lmsapp.ensure_exam_attempt_course();
