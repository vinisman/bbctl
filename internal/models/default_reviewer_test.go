package models

import (
	"strings"
	"testing"
)

func validDefaultReviewerCondition() DefaultReviewerCondition {
	return DefaultReviewerCondition{
		RequiredApprovals: 1,
		Reviewers:         []DefaultReviewerUser{{Name: "admin"}},
		ReviewerGroups:    []DefaultReviewerGroup{{Name: "developers"}},
		SourceMatcher: &DefaultReviewerMatcher{
			Id:   "feature/*",
			Type: &DefaultReviewerMatcherType{Id: "PATTERN"},
		},
		TargetMatcher: &DefaultReviewerMatcher{
			Id:   "refs/heads/main",
			Type: &DefaultReviewerMatcherType{Id: "BRANCH"},
		},
	}
}

func TestDefaultReviewerConditionNormalize(t *testing.T) {
	cond := DefaultReviewerCondition{
		Reviewers: []DefaultReviewerUser{
			{Id: 2, Name: "user2"},
			{Id: 1, Name: "user1b"},
			{Id: 1, Name: "user1a"},
		},
		ReviewerGroups: []DefaultReviewerGroup{
			{Id: 5, Name: "group5"},
			{Id: 3, Name: "group3b"},
			{Id: 3, Name: "group3a"},
		},
	}
	cond.Normalize()

	wantReviewers := []DefaultReviewerUser{
		{Id: 1, Name: "user1a"},
		{Id: 1, Name: "user1b"},
		{Id: 2, Name: "user2"},
	}
	for i, want := range wantReviewers {
		if cond.Reviewers[i] != want {
			t.Fatalf("reviewers[%d] = %+v, want %+v", i, cond.Reviewers[i], want)
		}
	}
	wantGroups := []DefaultReviewerGroup{
		{Id: 3, Name: "group3a"},
		{Id: 3, Name: "group3b"},
		{Id: 5, Name: "group5"},
	}
	for i, want := range wantGroups {
		if cond.ReviewerGroups[i] != want {
			t.Fatalf("reviewerGroups[%d] = %+v, want %+v", i, cond.ReviewerGroups[i], want)
		}
	}
}

func TestDefaultReviewerConditionValidate(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(c *DefaultReviewerCondition)
		requireID bool
		wantErr   string
	}{
		{name: "valid create", mutate: func(c *DefaultReviewerCondition) {}},
		{name: "valid update", mutate: func(c *DefaultReviewerCondition) { c.Id = 5 }, requireID: true},
		{name: "update without id", mutate: func(c *DefaultReviewerCondition) {}, requireID: true, wantErr: "id is required"},
		{name: "negative id", mutate: func(c *DefaultReviewerCondition) { c.Id = -1 }, wantErr: "id must be positive"},
		{name: "negative required approvals", mutate: func(c *DefaultReviewerCondition) { c.RequiredApprovals = -1 }, wantErr: "requiredApprovals must be >= 0"},
		{name: "missing source matcher", mutate: func(c *DefaultReviewerCondition) { c.SourceMatcher = nil }, wantErr: "sourceMatcher is required"},
		{name: "missing target matcher", mutate: func(c *DefaultReviewerCondition) { c.TargetMatcher = nil }, wantErr: "targetMatcher is required"},
		{name: "missing matcher id", mutate: func(c *DefaultReviewerCondition) { c.SourceMatcher.Id = " " }, wantErr: "sourceMatcher.id is required"},
		{name: "missing matcher type", mutate: func(c *DefaultReviewerCondition) { c.TargetMatcher.Type = nil }, wantErr: "targetMatcher.type.id is required"},
		{name: "missing matcher type id", mutate: func(c *DefaultReviewerCondition) { c.TargetMatcher.Type.Id = "" }, wantErr: "targetMatcher.type.id is required"},
		{name: "reviewer without id and name", mutate: func(c *DefaultReviewerCondition) { c.Reviewers = []DefaultReviewerUser{{Name: " "}} }, wantErr: "reviewers[0]: id or name is required"},
		{name: "reviewer negative id", mutate: func(c *DefaultReviewerCondition) { c.Reviewers = []DefaultReviewerUser{{Id: -2}} }, wantErr: "reviewers[0]: id must be positive"},
		{name: "group without id and name", mutate: func(c *DefaultReviewerCondition) { c.ReviewerGroups = []DefaultReviewerGroup{{Name: ""}} }, wantErr: "reviewerGroups[0]: id or name is required"},
		{name: "group negative id", mutate: func(c *DefaultReviewerCondition) { c.ReviewerGroups = []DefaultReviewerGroup{{Id: -3}} }, wantErr: "reviewerGroups[0]: id must be positive"},
		{name: "valid by id", mutate: func(c *DefaultReviewerCondition) {
			c.Reviewers = []DefaultReviewerUser{{Id: 52}}
			c.ReviewerGroups = []DefaultReviewerGroup{{Id: 3}}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cond := validDefaultReviewerCondition()
			tt.mutate(&cond)
			err := cond.Validate(tt.requireID)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got error %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
