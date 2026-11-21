CREATE UNIQUE INDEX workforce_assignment_org_key ON lmsapp.course_assignments(id,organization_id);
CREATE TABLE lmsapp.job_positions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL REFERENCES lmsapp.organizations(id),
 name VARCHAR(50) NOT NULL CHECK(char_length(trim(name))>0), description TEXT NOT NULL DEFAULT '', is_active BOOLEAN NOT NULL DEFAULT true,
 UNIQUE(id,organization_id), UNIQUE(organization_id,name)
);
CREATE TABLE lmsapp.position_memberships (
 user_id UUID PRIMARY KEY, organization_id UUID NOT NULL, position_id UUID NOT NULL, assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id),
 FOREIGN KEY(position_id,organization_id) REFERENCES lmsapp.job_positions(id,organization_id)
);
CREATE TABLE lmsapp.learning_programs (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL REFERENCES lmsapp.organizations(id), subdivision_id UUID,
 title VARCHAR(200) NOT NULL CHECK(char_length(trim(title))>0), description TEXT NOT NULL DEFAULT '',
 kind TEXT NOT NULL DEFAULT 'onboarding' CHECK(kind IN('onboarding','recertification')), base_date TEXT NOT NULL DEFAULT 'enrollment' CHECK(base_date IN('hire','enrollment')),
 recurrence_days INTEGER CHECK(recurrence_days BETWEEN 1 AND 3650), is_active BOOLEAN NOT NULL DEFAULT true, revision INTEGER NOT NULL DEFAULT 1,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE(id,organization_id),
 FOREIGN KEY(subdivision_id,organization_id) REFERENCES lmsapp.subdivisions(id,organization_id)
);
CREATE TABLE lmsapp.program_positions (
 organization_id UUID NOT NULL, program_id UUID NOT NULL, position_id UUID NOT NULL, PRIMARY KEY(program_id,position_id),
 FOREIGN KEY(program_id,organization_id) REFERENCES lmsapp.learning_programs(id,organization_id),
 FOREIGN KEY(position_id,organization_id) REFERENCES lmsapp.job_positions(id,organization_id)
);
CREATE TABLE lmsapp.program_steps (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, program_id UUID NOT NULL, ordinal INTEGER NOT NULL CHECK(ordinal>0),
 title VARCHAR(200) NOT NULL, course_id UUID, exam_id UUID, offset_days INTEGER NOT NULL DEFAULT 0 CHECK(offset_days BETWEEN 0 AND 3650), due_days INTEGER NOT NULL DEFAULT 7 CHECK(due_days BETWEEN 1 AND 3650),
 CHECK(num_nonnulls(course_id,exam_id)=1), UNIQUE(program_id,ordinal), UNIQUE(id,organization_id),
 FOREIGN KEY(program_id,organization_id) REFERENCES lmsapp.learning_programs(id,organization_id),
 FOREIGN KEY(course_id,organization_id) REFERENCES lmsapp.courses(id,organization_id), FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id)
);
CREATE TABLE lmsapp.workforce_enrollments (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, program_id UUID NOT NULL, user_id UUID NOT NULL,
 cycle INTEGER NOT NULL CHECK(cycle>0), program_revision INTEGER NOT NULL, title TEXT NOT NULL, anchor_at TIMESTAMPTZ NOT NULL, enrolled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 completed_at TIMESTAMPTZ, status TEXT NOT NULL DEFAULT 'active' CHECK(status IN('active','completed','paused')),
 UNIQUE(program_id,user_id,cycle), UNIQUE(id,organization_id),
 FOREIGN KEY(program_id,organization_id) REFERENCES lmsapp.learning_programs(id,organization_id), FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id)
);
CREATE TABLE lmsapp.workforce_enrollment_steps (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, enrollment_id UUID NOT NULL, ordinal INTEGER NOT NULL,
 title TEXT NOT NULL, course_id UUID, exam_id UUID, available_at TIMESTAMPTZ NOT NULL, due_at TIMESTAMPTZ NOT NULL,
 status TEXT NOT NULL DEFAULT 'queued' CHECK(status IN('queued','assigned','blocked','completed')), assignment_id UUID, completed_at TIMESTAMPTZ,
 retries INTEGER NOT NULL DEFAULT 0, last_error TEXT, next_retry_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK(num_nonnulls(course_id,exam_id)=1), UNIQUE(enrollment_id,ordinal), UNIQUE(id,organization_id),
 FOREIGN KEY(enrollment_id,organization_id) REFERENCES lmsapp.workforce_enrollments(id,organization_id),
 FOREIGN KEY(course_id,organization_id) REFERENCES lmsapp.courses(id,organization_id), FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id),
 FOREIGN KEY(assignment_id,organization_id) REFERENCES lmsapp.course_assignments(id,organization_id)
);
CREATE INDEX workforce_steps_due ON lmsapp.workforce_enrollment_steps(next_retry_at,available_at) WHERE status IN('queued','blocked');
CREATE TABLE lmsapp.workforce_step_material_reads (
 organization_id UUID NOT NULL, step_id UUID NOT NULL, lesson_block_id UUID NOT NULL, completed_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY(step_id,lesson_block_id),
 FOREIGN KEY(step_id,organization_id) REFERENCES lmsapp.workforce_enrollment_steps(id,organization_id), FOREIGN KEY(lesson_block_id,organization_id) REFERENCES lmsapp.lesson_blocks(id,organization_id)
);
CREATE TABLE lmsapp.practice_templates (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL REFERENCES lmsapp.organizations(id), subdivision_id UUID, title VARCHAR(200) NOT NULL,
 version INTEGER NOT NULL DEFAULT 1, steps JSONB NOT NULL CHECK(jsonb_typeof(steps)='array' AND jsonb_array_length(steps)>0), is_active BOOLEAN NOT NULL DEFAULT true,
 UNIQUE(id,organization_id), FOREIGN KEY(subdivision_id,organization_id) REFERENCES lmsapp.subdivisions(id,organization_id)
);
CREATE TABLE lmsapp.competencies (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, subdivision_id UUID, position_id UUID NOT NULL, title VARCHAR(200) NOT NULL,
 course_id UUID, exam_id UUID, practice_template_id UUID, validity_days INTEGER CHECK(validity_days BETWEEN 1 AND 3650), is_active BOOLEAN NOT NULL DEFAULT true,
 CHECK(num_nonnulls(course_id,exam_id,practice_template_id)>0), UNIQUE(id,organization_id),
 FOREIGN KEY(subdivision_id,organization_id) REFERENCES lmsapp.subdivisions(id,organization_id), FOREIGN KEY(position_id,organization_id) REFERENCES lmsapp.job_positions(id,organization_id),
 FOREIGN KEY(course_id,organization_id) REFERENCES lmsapp.courses(id,organization_id), FOREIGN KEY(exam_id,organization_id) REFERENCES lmsapp.exams(id,organization_id),
 FOREIGN KEY(practice_template_id,organization_id) REFERENCES lmsapp.practice_templates(id,organization_id)
);
CREATE TABLE lmsapp.practice_assignments (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, template_id UUID NOT NULL, user_id UUID NOT NULL, mentor_id UUID NOT NULL, competency_id UUID,
 template_version INTEGER NOT NULL, rubric_title TEXT NOT NULL, rubric JSONB NOT NULL, assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(), due_at TIMESTAMPTZ,
 submitted_at TIMESTAMPTZ, reviewer_id UUID, outcome TEXT CHECK(outcome IN('passed','failed')), checklist JSONB, notes TEXT NOT NULL DEFAULT '',
 CHECK(user_id<>mentor_id), CHECK((submitted_at IS NULL AND reviewer_id IS NULL AND outcome IS NULL) OR (submitted_at IS NOT NULL AND reviewer_id=mentor_id AND outcome IS NOT NULL)),
 UNIQUE(id,organization_id), FOREIGN KEY(template_id,organization_id) REFERENCES lmsapp.practice_templates(id,organization_id),
 FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id), FOREIGN KEY(mentor_id,organization_id) REFERENCES lmsapp.users(id,organization_id),
 FOREIGN KEY(reviewer_id,organization_id) REFERENCES lmsapp.users(id,organization_id), FOREIGN KEY(competency_id,organization_id) REFERENCES lmsapp.competencies(id,organization_id)
);
CREATE TABLE lmsapp.workforce_notifications (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), organization_id UUID NOT NULL, user_id UUID NOT NULL, enrollment_id UUID NOT NULL, step_id UUID,
 kind TEXT NOT NULL CHECK(kind IN('program','due','overdue','completed')), title TEXT NOT NULL, body TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id), FOREIGN KEY(enrollment_id,organization_id) REFERENCES lmsapp.workforce_enrollments(id,organization_id),
 FOREIGN KEY(step_id,organization_id) REFERENCES lmsapp.workforce_enrollment_steps(id,organization_id), UNIQUE(user_id,step_id,kind)
);
CREATE UNIQUE INDEX workforce_program_notice ON lmsapp.workforce_notifications(enrollment_id,kind) WHERE step_id IS NULL;
-- Submitted practical evidence is immutable, including its pinned rubric and reviewer.
CREATE FUNCTION lmsapp.protect_practical_evidence() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF current_setting('lmsapp.data_purge',true)='true' THEN IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF; END IF;
 IF OLD.submitted_at IS NOT NULL THEN RAISE EXCEPTION 'submitted assessment is immutable' USING ERRCODE='23514'; END IF; IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
END $$;
CREATE TRIGGER practical_evidence_immutable BEFORE UPDATE OR DELETE ON lmsapp.practice_assignments FOR EACH ROW EXECUTE FUNCTION lmsapp.protect_practical_evidence();
