ALTER TYPE lmsapp.exam_attempt_status ADD VALUE IF NOT EXISTS 'pending_review';
ALTER TABLE lmsapp.exam_attempts
 ADD COLUMN snapshot JSONB NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(snapshot)='object'),
 ADD COLUMN saved_answers JSONB NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(saved_answers)='array'),
 ADD COLUMN deadline_at TIMESTAMPTZ,
 ADD COLUMN reviewed_at TIMESTAMPTZ,
 ADD COLUMN reviewer_id UUID,
 ADD CONSTRAINT exam_attempt_reviewer_org_fk FOREIGN KEY(reviewer_id,organization_id) REFERENCES lmsapp.users(id,organization_id) ON DELETE RESTRICT;
-- Preserve duplicate legacy unfinished attempts as cancelled history before
-- enforcing one resumable attempt per employee/test.
WITH ranked AS(SELECT id,row_number() OVER(PARTITION BY user_id,exam_id ORDER BY attempt_number DESC,id DESC) AS n FROM lmsapp.exam_attempts WHERE status='in_progress')
UPDATE lmsapp.exam_attempts a SET status='cancelled',finished_at=COALESCE(finished_at,NOW()),is_final=true FROM ranked r WHERE a.id=r.id AND r.n>1;
-- Old unfinished attempts predate immutable snapshots. Cancel them as history;
-- a replacement attempt is allowed without consuming a graded-attempt quota.
UPDATE lmsapp.exam_attempts SET status='cancelled',finished_at=COALESCE(finished_at,NOW()),is_final=true WHERE status='in_progress' AND snapshot='{}'::jsonb;
CREATE UNIQUE INDEX uq_exam_attempt_in_progress ON lmsapp.exam_attempts(user_id,exam_id) WHERE status='in_progress';
CREATE TABLE lmsapp.employee_notification_reads (
 organization_id UUID NOT NULL,
 user_id UUID NOT NULL,
 notification_id TEXT NOT NULL CHECK(char_length(notification_id) BETWEEN 1 AND 100),
 read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(user_id,notification_id),
 FOREIGN KEY(user_id,organization_id) REFERENCES lmsapp.users(id,organization_id) ON DELETE CASCADE
);
