DROP TRIGGER sync_knowledge_item_media ON lmsapp.dishes;
DROP FUNCTION lmsapp.sync_knowledge_item_media();
DROP FUNCTION lmsapp.knowledge_content_media_ids(jsonb);
DROP TABLE lmsapp.knowledge_item_media;
ALTER TABLE lmsapp.dishes DROP CONSTRAINT dishes_id_organization_unique;

DROP VIEW lmsapp.active_question_options;
DROP VIEW lmsapp.active_questions;
DROP VIEW lmsapp.active_lesson_blocks;
DROP VIEW lmsapp.active_course_modules;

-- Older application builds require a position on every historically
-- referenced row. Append retired rows after the current content on rollback.
UPDATE lmsapp.course_modules c SET position=retired.pos FROM (
    SELECT r.id, COALESCE(max_pos.position,0)+row_number() OVER (PARTITION BY r.course_id ORDER BY r.id) AS pos
    FROM lmsapp.course_modules r
    LEFT JOIN (SELECT course_id,max(position) AS position FROM lmsapp.course_modules GROUP BY course_id) max_pos USING(course_id)
    WHERE r.position IS NULL
) retired WHERE c.id=retired.id;
UPDATE lmsapp.lesson_blocks b SET position=retired.pos FROM (
    SELECT r.id, COALESCE(max_pos.position,0)+row_number() OVER (PARTITION BY r.course_module_id ORDER BY r.id) AS pos
    FROM lmsapp.lesson_blocks r
    LEFT JOIN (SELECT course_module_id,max(position) AS position FROM lmsapp.lesson_blocks GROUP BY course_module_id) max_pos USING(course_module_id)
    WHERE r.position IS NULL
) retired WHERE b.id=retired.id;
UPDATE lmsapp.questions q SET position=retired.pos FROM (
    SELECT r.id, COALESCE(max_pos.position,0)+row_number() OVER (PARTITION BY r.exam_id ORDER BY r.id) AS pos
    FROM lmsapp.questions r
    LEFT JOIN (SELECT exam_id,max(position) AS position FROM lmsapp.questions GROUP BY exam_id) max_pos USING(exam_id)
    WHERE r.position IS NULL
) retired WHERE q.id=retired.id;
UPDATE lmsapp.question_options o SET position=retired.pos FROM (
    SELECT r.id, COALESCE(max_pos.position,0)+row_number() OVER (PARTITION BY r.question_id ORDER BY r.id) AS pos
    FROM lmsapp.question_options r
    LEFT JOIN (SELECT question_id,max(position) AS position FROM lmsapp.question_options GROUP BY question_id) max_pos USING(question_id)
    WHERE r.position IS NULL
) retired WHERE o.id=retired.id;

ALTER TABLE lmsapp.question_options ALTER COLUMN position SET NOT NULL;
ALTER TABLE lmsapp.questions ALTER COLUMN position SET NOT NULL;
ALTER TABLE lmsapp.lesson_blocks ALTER COLUMN position SET NOT NULL;
ALTER TABLE lmsapp.course_modules ALTER COLUMN position SET NOT NULL;
