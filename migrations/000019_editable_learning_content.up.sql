-- An absent position retires a record from live content without removing
-- progress, workforce reads or answer records that still reference its ID.
ALTER TABLE lmsapp.course_modules ALTER COLUMN position DROP NOT NULL;
ALTER TABLE lmsapp.lesson_blocks ALTER COLUMN position DROP NOT NULL;
ALTER TABLE lmsapp.questions ALTER COLUMN position DROP NOT NULL;
ALTER TABLE lmsapp.question_options ALTER COLUMN position DROP NOT NULL;

CREATE VIEW lmsapp.active_course_modules AS
SELECT * FROM lmsapp.course_modules WHERE position IS NOT NULL;

CREATE VIEW lmsapp.active_lesson_blocks AS
SELECT b.* FROM lmsapp.lesson_blocks b
JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=b.organization_id
WHERE b.position IS NOT NULL;

CREATE VIEW lmsapp.active_questions AS
SELECT * FROM lmsapp.questions WHERE position IS NOT NULL;

CREATE VIEW lmsapp.active_question_options AS
SELECT o.* FROM lmsapp.question_options o
JOIN lmsapp.active_questions q ON q.id=o.question_id AND q.organization_id=o.organization_id
WHERE o.position IS NOT NULL;

ALTER TABLE lmsapp.dishes ADD CONSTRAINT dishes_id_organization_unique UNIQUE(id,organization_id);

CREATE TABLE lmsapp.knowledge_item_media (
    organization_id uuid NOT NULL,
    item_id uuid NOT NULL,
    media_asset_id uuid NOT NULL,
    PRIMARY KEY (organization_id,item_id,media_asset_id),
    FOREIGN KEY (item_id,organization_id) REFERENCES lmsapp.dishes(id,organization_id) ON DELETE CASCADE,
    FOREIGN KEY (media_asset_id,organization_id) REFERENCES lmsapp.media_assets(id,organization_id) ON DELETE RESTRICT
);
CREATE INDEX knowledge_item_media_asset ON lmsapp.knowledge_item_media(organization_id,media_asset_id);

CREATE FUNCTION lmsapp.knowledge_content_media_ids(content jsonb)
RETURNS TABLE (media_asset_id uuid) LANGUAGE sql IMMUTABLE AS $$
    WITH references_in_content AS (
        SELECT content->>'media_asset_id' AS asset_id
        UNION ALL
        SELECT attachment->>'media_asset_id'
        FROM jsonb_array_elements(CASE WHEN jsonb_typeof(content->'attachments')='array'
            THEN content->'attachments' ELSE '[]'::jsonb END) attachment
        UNION ALL
        SELECT block->>'media_asset_id'
        FROM jsonb_array_elements(CASE WHEN jsonb_typeof(content->'blocks')='array'
            THEN content->'blocks' ELSE '[]'::jsonb END) block
    ), ids AS (
        SELECT CASE WHEN pg_input_is_valid(asset_id,'uuid') THEN asset_id::uuid END AS id
        FROM references_in_content
    )
    SELECT DISTINCT id FROM ids WHERE id IS NOT NULL;
$$;

-- Legacy entries can refer to assets that are already missing. Keep the
-- original text and valid same-organization references.
INSERT INTO lmsapp.knowledge_item_media(organization_id,item_id,media_asset_id)
SELECT d.organization_id,d.id,m.id
FROM lmsapp.dishes d
CROSS JOIN LATERAL lmsapp.knowledge_content_media_ids(d.components) a
JOIN lmsapp.media_assets m ON m.id=a.media_asset_id AND m.organization_id=d.organization_id;

CREATE FUNCTION lmsapp.sync_knowledge_item_media() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='UPDATE' THEN
        DELETE FROM lmsapp.knowledge_item_media WHERE organization_id=OLD.organization_id AND item_id=OLD.id;
    END IF;
    INSERT INTO lmsapp.knowledge_item_media(organization_id,item_id,media_asset_id)
    SELECT NEW.organization_id,NEW.id,a.media_asset_id
    FROM lmsapp.knowledge_content_media_ids(NEW.components) a
    ORDER BY a.media_asset_id;
    RETURN NEW;
END;
$$;

CREATE TRIGGER sync_knowledge_item_media
AFTER INSERT OR UPDATE OF components ON lmsapp.dishes
FOR EACH ROW EXECUTE FUNCTION lmsapp.sync_knowledge_item_media();

-- Attempts from before the snapshot schema may still have relational graded
-- answers. Capture their question text and options before permitting edits.
UPDATE lmsapp.exam_attempts a
SET snapshot=jsonb_build_object(
    'title',e.title,
    'passing_score_percent',e.passing_score_percent,
    'max_points',COALESCE((SELECT sum(q.points) FROM lmsapp.active_questions q
        WHERE q.organization_id=e.organization_id AND q.exam_id=e.id),0),
    'questions',COALESCE((SELECT jsonb_agg(jsonb_build_object(
        'id',q.id,'type',q.type,'question_text',q.question_text,'explanation',q.explanation,
        'position',q.position,'points',q.points,
        'options',COALESCE((SELECT jsonb_agg(jsonb_build_object(
            'id',o.id,'option_text',o.option_text,'position',o.position,'is_correct',o.is_correct
        ) ORDER BY o.position) FROM lmsapp.active_question_options o
            WHERE o.organization_id=q.organization_id AND o.question_id=q.id),'[]'::jsonb)
    ) ORDER BY q.position) FROM lmsapp.active_questions q
        WHERE q.organization_id=e.organization_id AND q.exam_id=e.id),'[]'::jsonb)
),
saved_answers=CASE WHEN a.saved_answers='[]'::jsonb THEN COALESCE((
    SELECT jsonb_agg(jsonb_build_object(
        'question_id',ans.question_id,'text_answer',COALESCE(ans.answer_text,''),
        'is_correct',ans.is_correct,'points_awarded',ans.points_awarded,
        'selected_option_ids',COALESCE((SELECT jsonb_agg(o.option_id ORDER BY o.option_id)
            FROM lmsapp.exam_attempt_answer_options o
            WHERE o.organization_id=ans.organization_id AND o.answer_id=ans.id),'[]'::jsonb)
    ) ORDER BY ans.question_id)
    FROM lmsapp.exam_attempt_answers ans WHERE ans.organization_id=a.organization_id AND ans.attempt_id=a.id
),'[]'::jsonb) ELSE a.saved_answers END
FROM lmsapp.exams e
WHERE a.organization_id=e.organization_id AND a.exam_id=e.id AND a.snapshot='{}'::jsonb;

UPDATE lmsapp.exam_attempts a SET snapshot=a.snapshot||jsonb_build_object('course_title',c.title)
FROM lmsapp.courses c WHERE a.organization_id=c.organization_id AND a.course_id=c.id AND NOT (a.snapshot ? 'course_title');
