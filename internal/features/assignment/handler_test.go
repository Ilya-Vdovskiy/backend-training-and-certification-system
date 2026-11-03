package assignment

import (
	"testing"

	"github.com/google/uuid"
)

func TestCreateRequestValidateTarget(t *testing.T) {
	course := uuid.NewString()
	user := uuid.NewString()
	subdivision := uuid.NewString()
	tests := []struct {
		name string
		req  createRequest
		want bool
	}{
		{"organization", createRequest{CourseID: course, TargetType: "organization"}, true},
		{"subdivision", createRequest{CourseID: course, TargetType: "subdivision", SubdivisionID: &subdivision}, true},
		{"user", createRequest{CourseID: course, TargetType: "user", UserID: &user}, true},
		{"ambiguous", createRequest{CourseID: course, TargetType: "organization", UserID: &user}, false},
		{"cross target", createRequest{CourseID: course, TargetType: "user", UserID: &user, SubdivisionID: &subdivision}, false},
		{"missing", createRequest{CourseID: course, TargetType: "user"}, false},
		{"bad uuid", createRequest{CourseID: course, TargetType: "user", UserID: ptr("invalid")}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, valid := test.req.validate()
			if valid != test.want {
				t.Fatalf("valid = %v, want %v", valid, test.want)
			}
		})
	}
}

func ptr(value string) *string { return &value }
