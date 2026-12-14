package learning

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

func testSnapshot() examSnapshot {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	return examSnapshot{Title: "Safety", PassingScorePercent: 70, MaxPoints: 7, Questions: []questionSnapshot{{ID: uuid.New(), Type: "single_choice", Text: "Single", Points: 2, Explanation: stringPointer("SECRET EXPLANATION"), Options: []optionSnapshot{{ID: a, Text: "A", Correct: true}, {ID: b, Text: "B"}}}, {ID: uuid.New(), Type: "multiple_choice", Text: "Multiple", Points: 3, Options: []optionSnapshot{{ID: c, Text: "C", Correct: true}, {ID: d, Text: "D", Correct: true}}}, {ID: uuid.New(), Type: "free_text", Text: "Explain", Points: 2, Options: []optionSnapshot{}}}}
}
func stringPointer(v string) *string { return &v }

func TestCancelledEmployeeRequestDoesNotReportServerError(t *testing.T) {
	w := httptest.NewRecorder()
	respond(w, fmt.Errorf("load learning: %w", context.Canceled))
	if w.Code != statusClientClosedRequest {
		t.Fatalf("cancelled request returned %d, want %d", w.Code, statusClientClosedRequest)
	}
}

func TestEmployeeRoutesRejectAdministrativeSessions(t *testing.T) {
	h := New(nil)
	for _, route := range h.Routes() {
		if !strings.HasPrefix(route.Path, "/employee/") {
			continue
		}
		for _, role := range []string{"", "owner", "admin", "super_admin"} {
			r := httptest.NewRequest(route.Method, "/employee/test", nil)
			if role != "" {
				r = r.WithContext(coreauth.WithPrincipal(r.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: role, SubdivisionIDs: []uuid.UUID{uuid.New()}}))
			}
			w := httptest.NewRecorder()
			route.Handler(w, r)
			want := http.StatusForbidden
			if role == "" {
				want = http.StatusUnauthorized
			}
			if w.Code != want {
				t.Errorf("%s role%s status%d want%d", route.Path, role, w.Code, want)
			}
		}
	}
}
func TestAttemptPublicViewNeverLeaksKeysBeforeFinalGrading(t *testing.T) {
	s := testSnapshot()
	answers, _, _ := gradeChoices(s, []Answer{{QuestionID: s.Questions[0].ID, SelectedOptionIDs: []uuid.UUID{s.Questions[0].Options[0].ID}}})
	score := 2
	for _, status := range []string{"in_progress", "pending_review"} {
		a := Attempt{Status: status, ScorePoints: &score, ScorePercent: &score, snapshot: s, Answers: append([]Answer(nil), answers...)}
		out := publicAttempt(a, false)
		encoded, _ := json.Marshal(out)
		for _, secret := range []string{"SECRET EXPLANATION", "is_correct", "points_awarded", "snapshot"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("%s leaked %s: %s", status, secret, encoded)
			}
		}
		if out.ScorePercent != nil || out.ScorePoints != nil {
			t.Fatal("provisional score leaked")
		}
	}
	final := publicAttempt(Attempt{Status: "passed", snapshot: s, Answers: answers}, false)
	if final.Questions[0].Options[0].Correct == nil || !*final.Questions[0].Options[0].Correct || final.Questions[0].Explanation == nil {
		t.Fatal("finished result lacks review information")
	}
}
func TestAutosaveRejectsForeignQuestionsOptionsAndClientScores(t *testing.T) {
	s := testSnapshot()
	good := Answer{QuestionID: s.Questions[0].ID, SelectedOptionIDs: []uuid.UUID{s.Questions[0].Options[0].ID}}
	if err := validateAnswers(s, []Answer{good}); err != nil {
		t.Fatal(err)
	}
	score := 2
	for name, input := range map[string][]Answer{"foreign question": {{QuestionID: uuid.New()}}, "foreign option": {{QuestionID: good.QuestionID, SelectedOptionIDs: []uuid.UUID{uuid.New()}}}, "duplicate question": {good, good}, "duplicate option": {{QuestionID: good.QuestionID, SelectedOptionIDs: []uuid.UUID{good.SelectedOptionIDs[0], good.SelectedOptionIDs[0]}}}, "forged grade": {{QuestionID: good.QuestionID, PointsAwarded: &score}}, "text on choice": {{QuestionID: good.QuestionID, TextAnswer: "A"}}, "choice on free text": {{QuestionID: s.Questions[2].ID, SelectedOptionIDs: good.SelectedOptionIDs}}} {
		t.Run(name, func(t *testing.T) {
			if err := validateAnswers(s, input); err == nil {
				t.Fatal("invalid answer accepted")
			}
		})
	}
}
func TestServerGradesExactOptionSetsAndRequiresFreeTextReview(t *testing.T) {
	s := testSnapshot()
	input := []Answer{{QuestionID: s.Questions[0].ID, SelectedOptionIDs: []uuid.UUID{s.Questions[0].Options[0].ID}}, {QuestionID: s.Questions[1].ID, SelectedOptionIDs: []uuid.UUID{s.Questions[1].Options[0].ID}}, {QuestionID: s.Questions[2].ID, TextAnswer: "Explanation"}}
	answers, points, pending := gradeChoices(s, input)
	if points != 2 || !pending || *answers[1].PointsAwarded != 0 || answers[2].PointsAwarded != nil {
		t.Fatalf("partial multiple choice or free text was auto-awarded: %d %+v", points, answers)
	}
	input[1].SelectedOptionIDs = append(input[1].SelectedOptionIDs, s.Questions[1].Options[1].ID)
	_, points, _ = gradeChoices(s, input)
	if points != 5 {
		t.Fatalf("exact choice set score=%d", points)
	}
}
func TestManualReviewRequiresCompleteBoundedFreeTextGrades(t *testing.T) {
	s := testSnapshot()
	answers, _, _ := gradeChoices(s, nil)
	valid := gradeInput{}
	valid.Scores = append(valid.Scores, struct {
		QuestionID    uuid.UUID `json:"question_id"`
		PointsAwarded int       `json:"points_awarded"`
	}{QuestionID: s.Questions[2].ID, PointsAwarded: 1})
	graded, score, err := applyManualGrades(s, answers, valid)
	if err != nil || score != 1 || graded[2].PointsAwarded == nil || *graded[2].PointsAwarded != 1 {
		t.Fatal("valid partial free text grade rejected")
	}
	for _, points := range []int{-1, 3} {
		bad := valid
		bad.Scores = append([]struct {
			QuestionID    uuid.UUID `json:"question_id"`
			PointsAwarded int       `json:"points_awarded"`
		}(nil), valid.Scores...)
		bad.Scores[0].PointsAwarded = points
		if _, _, err = applyManualGrades(s, answers, bad); err == nil {
			t.Fatal("out-of-range grade accepted")
		}
	}
	if _, _, err = applyManualGrades(s, answers, gradeInput{}); err == nil {
		t.Fatal("missing review score accepted")
	}
	duplicate := valid
	duplicate.Scores = append(duplicate.Scores, duplicate.Scores[0])
	if _, _, err = applyManualGrades(s, answers, duplicate); err == nil {
		t.Fatal("duplicated review score accepted")
	}
}
func TestAttemptTimerAndProgressHaveServerBoundaries(t *testing.T) {
	deadline := time.Now().UTC()
	a := Attempt{Status: "in_progress", DeadlineAt: &deadline}
	if isExpired(a, deadline.Add(-time.Nanosecond)) || !isExpired(a, deadline) {
		t.Fatal("deadline boundary incorrect")
	}
	a.Status = "pending_review"
	if isExpired(a, deadline.Add(time.Hour)) {
		t.Fatal("submitted attempt expired twice")
	}
	status, percent := progressState(2, 3, true)
	if status != "in_progress" || percent >= 100 {
		t.Fatal("linked test unit bypassed")
	}
	status, percent = progressState(3, 3, true)
	if status != "completed" || percent != 100 {
		t.Fatal("completed units not completed")
	}
	status, percent = progressState(0, 0, true)
	if status == "completed" || percent == 100 {
		t.Fatal("empty course completed")
	}
}

func TestCancelledAttemptPreservesOnlyOwnResultMetadata(t *testing.T) {
	s := testSnapshot()
	points := 7
	a := publicAttempt(Attempt{ID: uuid.New(), Status: "cancelled", Title: s.Title, snapshot: s, ScorePoints: &points, ScorePercent: &points, Answers: []Answer{{QuestionID: s.Questions[0].ID, TextAnswer: "private draft"}}}, false)
	encoded, _ := json.Marshal(a)
	if len(a.Questions) != 0 || len(a.Answers) != 0 || a.ScorePercent != nil || strings.Contains(string(encoded), "private draft") || strings.Contains(string(encoded), "SECRET EXPLANATION") {
		t.Fatal("revoked attempt exposed training content or invented a grade")
	}
	if a.Status != "cancelled" || a.Title != s.Title {
		t.Fatal("cancellation erased own history identity")
	}
}
