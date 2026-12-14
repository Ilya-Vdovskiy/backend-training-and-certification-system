package main

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// All IDs are stable across machines and runs. The namespace differs from
// seed-demo so this command cannot accidentally claim an account ID.
func fixtureID(key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("training-system/demo-learning/v1/"+key))
}

func accountID(key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("training-system/demo/v1/"+key))
}

type record struct {
	Key string    `json:"key"`
	ID  uuid.UUID `json:"id"`
}

type orgFixture struct {
	Slug           string              `json:"slug"`
	ID             uuid.UUID           `json:"id"`
	SubdivisionIDs []uuid.UUID         `json:"subdivision_ids"`
	UserIDs        []uuid.UUID         `json:"user_ids"`
	Courses        []courseFixture     `json:"courses"`
	Exams          []examFixture       `json:"exams"`
	Collections    []collectionFixture `json:"collections"`
	Assignments    []assignmentFixture `json:"assignments"`
}

type courseFixture struct {
	record
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Category       string          `json:"category"`
	Status         string          `json:"status"`
	Duration       int             `json:"duration"`
	SubdivisionIDs []uuid.UUID     `json:"subdivision_ids"`
	Modules        []moduleFixture `json:"modules"`
}
type moduleFixture struct {
	record
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Position    int            `json:"position"`
	Blocks      []blockFixture `json:"blocks"`
}
type blockFixture struct {
	record
	Type     string          `json:"type"`
	Position int             `json:"position"`
	Content  json.RawMessage `json:"content"`
}
type examFixture struct {
	record
	CourseID         *uuid.UUID        `json:"course_id"`
	Title            string            `json:"title"`
	Description      string            `json:"description"`
	Passing          int               `json:"passing_score_percent"`
	MaxAttempts      *int              `json:"max_attempts"`
	TimeLimit        *int              `json:"time_limit_minutes"`
	ShuffleQuestions bool              `json:"shuffle_questions"`
	ShuffleOptions   bool              `json:"shuffle_options"`
	SubdivisionIDs   []uuid.UUID       `json:"subdivision_ids"`
	Questions        []questionFixture `json:"questions"`
}
type questionFixture struct {
	record
	Type        string          `json:"type"`
	Text        string          `json:"question_text"`
	Explanation string          `json:"explanation"`
	Position    int             `json:"position"`
	Points      int             `json:"points"`
	Options     []optionFixture `json:"options"`
}
type optionFixture struct {
	record
	Text     string `json:"option_text"`
	Position int    `json:"position"`
	Correct  bool   `json:"is_correct"`
}
type collectionFixture struct {
	record
	Title          string        `json:"title"`
	Subtitle       string        `json:"subtitle"`
	SubdivisionIDs []uuid.UUID   `json:"subdivision_ids"`
	Items          []itemFixture `json:"items"`
}
type itemFixture struct {
	record
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Instructions string          `json:"instructions"`
	Position     int             `json:"position"`
	Content      json.RawMessage `json:"content"`
}
type assignmentFixture struct {
	record
	CourseID      *uuid.UUID `json:"course_id"`
	ExamID        *uuid.UUID `json:"exam_id"`
	SubdivisionID *uuid.UUID `json:"subdivision_id"`
	UserID        *uuid.UUID `json:"user_id"`
	Status        string     `json:"status"`
	DueDays       int        `json:"due_days"`
}

func ptr[T any](v T) *T               { return &v }
func jsonValue(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func rec(key string) record           { return record{Key: key, ID: fixtureID(key)} }

type orgSpec struct {
	slug           string
	topics         [6]string
	service, guide string
}

var orgSpecs = []orgSpec{
	{"sever", [6]string{"Ориентация в пространстве", "Безопасность гостей", "Работа с резидентами", "Стандарты коммуникации", "План вводного курса", "История пространства"}, "Бронирование переговорной", "Подготовка переговорной"},
	{"pulse", [6]string{"Знакомство с площадкой", "Безопасность мероприятий", "Встреча гостей", "Сервис на событии", "План сезонного обучения", "История клуба"}, "Встреча группы гостей", "Подготовка зала к событию"},
	{"kontur", [6]string{"Навигация по площадке", "Безопасность экспозиций", "Помощь посетителю", "Сервис мастерских", "План новой выставки", "История центра"}, "Запись на мастерскую", "Подготовка зоны мастерской"},
}

func buildFixture() []orgFixture {
	result := make([]orgFixture, 0, len(orgSpecs))
	for _, spec := range orgSpecs {
		o := orgFixture{Slug: spec.slug, ID: accountID(spec.slug)}
		for i := 1; i <= 2; i++ {
			o.SubdivisionIDs = append(o.SubdivisionIDs, accountID(fmt.Sprintf("%s/subdivision/%d", spec.slug, i)))
			o.UserIDs = append(o.UserIDs, accountID(fmt.Sprintf("%s.d%02d.e01", spec.slug, i)))
		}
		for i, title := range spec.topics {
			key := fmt.Sprintf("%s/course/%d", spec.slug, i+1)
			c := courseFixture{record: rec(key), Title: title, Description: "Практический материал для команды площадки. Примеры адаптируются под локальные правила организации.", Duration: 20 + i*5}
			switch i {
			case 0:
				c.Category, c.Status = "mandatory", "published"
			case 1:
				c.Category, c.Status, c.SubdivisionIDs = "urgent", "published", []uuid.UUID{o.SubdivisionIDs[0]}
			case 2:
				c.Category, c.Status, c.SubdivisionIDs = "additional", "published", []uuid.UUID{o.SubdivisionIDs[1]}
			case 3:
				c.Category, c.Status = "additional", "published"
			case 4:
				c.Category, c.Status, c.SubdivisionIDs = "additional", "draft", []uuid.UUID{o.SubdivisionIDs[0]}
			case 5:
				c.Category, c.Status = "additional", "archived"
			}
			moduleCount := 2
			if i >= 4 {
				moduleCount = 1
			}
			for j := 1; j <= moduleCount; j++ {
				mk := fmt.Sprintf("%s/module/%d", key, j)
				m := moduleFixture{record: rec(mk), Title: []string{"Основы", "Практика"}[j-1], Description: "Короткие инструкции и контрольные действия", Position: j}
				blockTypes := []string{"text", "list", "checklist", "quote", "warning", "text"}
				for k := 1; k <= 3; k++ {
					t := blockTypes[((j-1)*3+k-1)%len(blockTypes)]
					content := map[string]any{"text": fmt.Sprintf("**%s.** Проверьте текущую информацию у администратора перед сменой.", title)}
					switch t {
					case "list":
						content = map[string]any{"items": []string{"Уточните запрос гостя", "Проверьте доступные ресурсы", "Подтвердите следующий шаг"}}
					case "checklist":
						content = map[string]any{"items": []map[string]any{{"text": "Проверить готовность зоны", "checked": false}, {"text": "Сообщить команде о замечаниях", "checked": false}}}
					case "quote":
						content = map[string]any{"text": "Если информации не хватает, уточните её у ответственного сотрудника."}
					case "warning":
						content = map[string]any{"text": "При угрозе безопасности прекратите обслуживание и следуйте локальной инструкции."}
					}
					bk := fmt.Sprintf("%s/block/%d", mk, k)
					m.Blocks = append(m.Blocks, blockFixture{record: rec(bk), Type: t, Position: k, Content: jsonValue(content)})
				}
				c.Modules = append(c.Modules, m)
			}
			o.Courses = append(o.Courses, c)
		}
		for i := 0; i < 3; i++ {
			key := fmt.Sprintf("%s/exam/%d", spec.slug, i+1)
			e := examFixture{record: rec(key), Title: []string{"Проверка вводного курса", "Проверка работы с гостями", "Самостоятельный тест по площадке"}[i], Description: "Проверьте знания на практических ситуациях.", Passing: []int{70, 80, 60}[i], ShuffleQuestions: i != 1, ShuffleOptions: false}
			if i == 0 {
				e.CourseID = ptr(o.Courses[0].ID)
				e.MaxAttempts = ptr(3)
				e.TimeLimit = ptr(20)
			}
			if i == 1 {
				e.CourseID = ptr(o.Courses[2].ID)
				e.SubdivisionIDs = []uuid.UUID{o.SubdivisionIDs[1]}
				e.MaxAttempts = ptr(2)
				e.TimeLimit = ptr(15)
			}
			if i == 2 {
				e.TimeLimit = ptr(10)
			} // unlimited attempts
			for j, typ := range []string{"single_choice", "multiple_choice", "free_text"} {
				qk := fmt.Sprintf("%s/question/%d", key, j+1)
				q := questionFixture{record: rec(qk), Type: typ, Text: []string{"Что следует сделать при новом запросе гостя?", "Какие действия помогают безопасной работе?", "Опишите, как передать нерешённый вопрос коллеге."}[j], Explanation: "Ориентируйтесь на регламент вашей площадки.", Position: j + 1, Points: []int{2, 3, 4}[j]}
				if j < 2 {
					options := [][]string{{"Уточнить запрос и проверить информацию", "Предположить ответ", "Не отвечать"}, {"Проверить готовность зоны", "Сообщить о риске ответственному", "Игнорировать замечание"}}[j]
					for k, ot := range options {
						q.Options = append(q.Options, optionFixture{record: rec(fmt.Sprintf("%s/option/%d", qk, k+1)), Text: ot, Position: k + 1, Correct: k == 0 || (j == 1 && k == 1)})
					}
				}
				e.Questions = append(e.Questions, q)
			}
			o.Exams = append(o.Exams, e)
		}
		for i := 0; i < 2; i++ {
			key := fmt.Sprintf("%s/collection/%d", spec.slug, i+1)
			c := collectionFixture{record: rec(key), Title: []string{"Общий справочник", "Рабочие инструкции"}[i], Subtitle: "Материалы для быстрой подсказки"}
			if i == 1 {
				c.SubdivisionIDs = []uuid.UUID{o.SubdivisionIDs[0]}
			}
			items := []struct {
				typ, name, description, text string
				steps                        []string
			}{
				{"information", spec.guide, "Порядок подготовки рабочей зоны.", "**До начала смены** подготовьте рабочее место.", []string{"Проверьте расписание", "Подготовьте оборудование", "Сообщите ответственному о готовности"}},
				{"service", spec.service, "Последовательность обслуживания гостя.", "Уточните, какую помощь ожидает гость.", []string{"Уточните запрос", "Проверьте доступность", "Подтвердите детали"}},
				{"information", "Контакты и эскалация", "К кому обратиться при сложном вопросе.", "**Сначала** сообщите дежурному администратору. При угрозе безопасности используйте локальный план действий.", []string{"Дежурный администратор", "Ответственный за безопасность"}},
			}
			for j, item := range items {
				blocks := []map[string]any{
					{"type": "text", "position": 1, "content": map[string]any{"text": item.text}},
					{"type": "list", "position": 2, "content": map[string]any{"items": item.steps}},
				}
				c.Items = append(c.Items, itemFixture{record: rec(fmt.Sprintf("%s/item/%d", key, j+1)), Type: item.typ, Name: item.name, Description: item.description, Position: j + 1, Content: jsonValue(map[string]any{"blocks": blocks})})
			}
			o.Collections = append(o.Collections, c)
		}
		assign := func(i int, courseID, examID, subdivisionID, userID *uuid.UUID, status string, due int) {
			o.Assignments = append(o.Assignments, assignmentFixture{record: rec(fmt.Sprintf("%s/assignment/%d", spec.slug, i)), CourseID: courseID, ExamID: examID, SubdivisionID: subdivisionID, UserID: userID, Status: status, DueDays: due})
		}
		assign(1, ptr(o.Courses[0].ID), nil, nil, nil, "assigned", 7)
		assign(2, ptr(o.Courses[0].ID), nil, ptr(o.SubdivisionIDs[0]), nil, "assigned", 7)
		assign(3, ptr(o.Courses[0].ID), nil, nil, ptr(o.UserIDs[0]), "assigned", 7)
		assign(4, ptr(o.Courses[2].ID), nil, nil, ptr(o.UserIDs[1]), "assigned", 3)
		assign(5, nil, ptr(o.Exams[1].ID), ptr(o.SubdivisionIDs[1]), nil, "assigned", 7)
		assign(6, nil, ptr(o.Exams[2].ID), nil, ptr(o.UserIDs[0]), "overdue", -2)
		assign(7, ptr(o.Courses[3].ID), nil, nil, ptr(o.UserIDs[0]), "cancelled", -1)
		assign(8, nil, ptr(o.Exams[2].ID), nil, nil, "assigned", 14)
		result = append(result, o)
	}
	return result
}

type manifest struct {
	Version       string         `json:"version"`
	Organizations []orgFixture   `json:"organizations"`
	Counts        map[string]int `json:"counts"`
}

func buildManifest(orgs []orgFixture) manifest {
	m := manifest{Version: "demo-learning/v1", Organizations: orgs, Counts: map[string]int{"organizations": len(orgs)}}
	for _, o := range orgs {
		m.Counts["courses"] += len(o.Courses)
		m.Counts["exams"] += len(o.Exams)
		m.Counts["collections"] += len(o.Collections)
		m.Counts["assignments"] += len(o.Assignments)
		for _, c := range o.Courses {
			m.Counts["modules"] += len(c.Modules)
			m.Counts["course_subdivisions"] += len(c.SubdivisionIDs)
			for _, mod := range c.Modules {
				m.Counts["blocks"] += len(mod.Blocks)
			}
		}
		for _, e := range o.Exams {
			m.Counts["questions"] += len(e.Questions)
			m.Counts["exam_subdivisions"] += len(e.SubdivisionIDs)
			for _, q := range e.Questions {
				m.Counts["options"] += len(q.Options)
			}
		}
		for _, c := range o.Collections {
			m.Counts["items"] += len(c.Items)
			m.Counts["layout_subdivisions"] += len(c.SubdivisionIDs)
		}
	}
	return m
}
