package analytics

var trainingDetailsQuery = `
SELECT
    COALESCE((
        SELECT jsonb_agg(to_jsonb(delay) ORDER BY delay.due_at, delay.step_id)
        FROM (
            SELECT s.id AS step_id, en.id AS enrollment_id, en.user_id,
                concat_ws(' ', u.last_name, u.first_name) AS employee_name,
                en.title AS program_title, s.title AS step_title, s.status,
                s.due_at, s.last_error, CASE WHEN s.status = 'blocked'
                    THEN 'review_scope_or_content' ELSE 'remind_employee' END AS next_action
            FROM lmsapp.workforce_enrollment_steps s
            JOIN lmsapp.workforce_enrollments en
                ON en.id = s.enrollment_id AND en.organization_id = s.organization_id
            JOIN lmsapp.learning_programs p
                ON p.id = en.program_id AND p.organization_id = en.organization_id
            JOIN lmsapp.users u ON u.id = en.user_id AND u.organization_id = en.organization_id
            WHERE en.organization_id = $1 AND en.status = 'active' AND s.status <> 'completed'
                AND (s.due_at < now() OR s.status = 'blocked')
                AND ($2::uuid[] IS NULL OR (
                    u.subdivision_id = ANY($2) AND (p.subdivision_id IS NULL OR p.subdivision_id = ANY($2))
                ))
            ORDER BY s.due_at, s.id LIMIT 50
        ) delay
    ), '[]'::jsonb),
    COALESCE((
        SELECT jsonb_agg(to_jsonb(question) ORDER BY question.incorrect_answers DESC, question.question_id, question.question_text)
        FROM (
            SELECT a.exam_id, ans.question_id,
                COALESCE(snapshot.value->>'question_text', q.question_text, 'Вопрос из попытки') AS question_text,
                max(COALESCE(a.snapshot->>'title', e.title)) AS exam_title,
                count(*) AS answers, count(*) FILTER (WHERE NOT ans.is_correct) AS incorrect_answers,
                round(100.0 * count(*) FILTER (WHERE NOT ans.is_correct) / count(*), 1) AS error_percent,
                'review_question_and_training' AS next_action
            FROM lmsapp.exam_attempt_answers ans
            JOIN lmsapp.exam_attempts a ON a.id = ans.attempt_id AND a.organization_id = ans.organization_id
            JOIN lmsapp.users u ON u.id = a.user_id AND u.organization_id = a.organization_id
            JOIN lmsapp.exams e ON e.id = a.exam_id AND e.organization_id = a.organization_id
            LEFT JOIN lmsapp.questions q ON q.id = ans.question_id AND q.organization_id = ans.organization_id
            LEFT JOIN LATERAL (
                SELECT value FROM jsonb_array_elements(CASE
                    WHEN jsonb_typeof(a.snapshot->'questions') = 'array' THEN a.snapshot->'questions'
                    ELSE '[]'::jsonb END)
                WHERE value->>'id' = ans.question_id::text LIMIT 1
            ) snapshot ON true
            WHERE a.organization_id = $1 AND a.status IN ('passed', 'failed') AND ans.is_correct IS NOT NULL
                AND ($2::uuid[] IS NULL OR (u.subdivision_id = ANY($2) AND ` + attemptInEmployeeSubdivision + `))
            GROUP BY a.exam_id, ans.question_id, COALESCE(snapshot.value->>'question_text', q.question_text, 'Вопрос из попытки')
            HAVING count(*) FILTER (WHERE NOT ans.is_correct) > 0
            ORDER BY incorrect_answers DESC, ans.question_id, question_text LIMIT 50
        ) question
    ), '[]'::jsonb)`
