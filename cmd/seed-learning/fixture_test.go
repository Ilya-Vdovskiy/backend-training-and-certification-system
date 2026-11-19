package main

import (
	"testing"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/course"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/exam"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/knowledge"
	"github.com/google/uuid"
)

func TestFixtureIsStableCompleteAndAPIValid(t *testing.T) {
	orgs := buildFixture()
	counts := buildManifest(orgs).Counts
	want := map[string]int{"organizations": 3, "courses": 18, "modules": 30, "blocks": 90, "course_subdivisions": 9, "exams": 9, "questions": 27, "options": 54, "exam_subdivisions": 3, "collections": 6, "items": 18, "layout_subdivisions": 3, "assignments": 24}
	for key, n := range want {
		if counts[key] != n {
			t.Errorf("%s: got %d, want %d", key, counts[key], n)
		}
	}
	seen := map[uuid.UUID]string{}
	check := func(id uuid.UUID, key string) {
		if id == uuid.Nil {
			t.Errorf("empty ID for %s", key)
		}
		if old := seen[id]; old != "" {
			t.Errorf("duplicate ID %s: %s and %s", id, old, key)
		}
		seen[id] = key
	}
	for _, o := range orgs {
		for _, c := range o.Courses {
			check(c.ID, c.Key)
			input := course.Input{SubdivisionIDs: c.SubdivisionIDs, Title: c.Title, Category: c.Category, Duration: &c.Duration}
			for _, m := range c.Modules {
				check(m.ID, m.Key)
				cm := course.Module{Title: m.Title, Position: m.Position}
				for _, b := range m.Blocks {
					check(b.ID, b.Key)
					if b.Type == "recipe" {
						t.Errorf("legacy recipe block in %s", b.Key)
					}
					cm.Blocks = append(cm.Blocks, course.Block{Type: b.Type, Position: b.Position, Content: b.Content})
				}
				input.Modules = append(input.Modules, cm)
			}
			if err := input.Validate(); err != nil {
				t.Errorf("course %s: %v", c.Key, err)
			}
		}
		for _, e := range o.Exams {
			check(e.ID, e.Key)
			input := exam.Input{SubdivisionIDs: e.SubdivisionIDs, CourseID: e.CourseID, Title: e.Title, PassingScorePercent: e.Passing, MaxAttempts: e.MaxAttempts, TimeLimitMinutes: e.TimeLimit, ShuffleQuestions: e.ShuffleQuestions, ShuffleOptions: e.ShuffleOptions}
			for _, q := range e.Questions {
				check(q.ID, q.Key)
				eq := exam.Question{Type: q.Type, Text: q.Text, Position: q.Position, Points: q.Points}
				for _, opt := range q.Options {
					check(opt.ID, opt.Key)
					eq.Options = append(eq.Options, exam.Option{Text: opt.Text, Position: opt.Position, IsCorrect: opt.Correct})
				}
				input.Questions = append(input.Questions, eq)
			}
			if err := input.Validate(); err != nil {
				t.Errorf("exam %s: %v", e.Key, err)
			}
		}
		for _, c := range o.Collections {
			check(c.ID, c.Key)
			if err := (knowledge.CollectionInput{Title: c.Title, Subtitle: &c.Subtitle, SubdivisionIDs: c.SubdivisionIDs}).Validate(); err != nil {
				t.Errorf("collection %s: %v", c.Key, err)
			}
			for _, item := range c.Items {
				check(item.ID, item.Key)
				if item.Type == "recipe" {
					t.Errorf("legacy recipe item in %s", item.Key)
				}
				if err := (knowledge.ItemInput{Type: item.Type, Name: item.Name, Description: &item.Description, Instructions: &item.Instructions, Content: item.Content, Position: item.Position}).Validate(); err != nil {
					t.Errorf("item %s: %v", item.Key, err)
				}
			}
		}
		for _, a := range o.Assignments {
			check(a.ID, a.Key)
			if (a.CourseID == nil) == (a.ExamID == nil) {
				t.Errorf("assignment %s must have exactly one target content", a.Key)
			}
			if a.SubdivisionID != nil && a.UserID != nil {
				t.Errorf("assignment %s has two recipients", a.Key)
			}
		}
	}
	if len(seen) != 18+30+90+9+27+54+6+18+24 {
		t.Errorf("unexpected unique ID count %d", len(seen))
	}
	if fixtureID("sever/course/1") != buildFixture()[0].Courses[0].ID {
		t.Error("unstable fixture ID")
	}
}
