package models

import (
	"fmt"
	"sort"
	"strings"
)

// DefaultReviewerMatcherType identifies the kind of ref matcher used in a
// default reviewer condition (for example BRANCH, PATTERN or ANY_REF).
type DefaultReviewerMatcherType struct {
	Id   string `json:"id,omitempty" yaml:"id,omitempty"`
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// DefaultReviewerMatcher describes a source or target ref matcher of a default
// reviewer condition.
type DefaultReviewerMatcher struct {
	DisplayId string                      `json:"displayId,omitempty" yaml:"displayId,omitempty"`
	Id        string                      `json:"id,omitempty" yaml:"id,omitempty"`
	Type      *DefaultReviewerMatcherType `json:"type,omitempty" yaml:"type,omitempty"`
}

// DefaultReviewerUser is a user referenced by a default reviewer condition.
// The ID is resolved from the username when only the name is provided.
type DefaultReviewerUser struct {
	Id   int32  `json:"id,omitempty" yaml:"id,omitempty"`
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// DefaultReviewerGroup is a reviewer group referenced by a default reviewer
// condition. The ID is resolved by name within the configured scope.
type DefaultReviewerGroup struct {
	Id          int64  `json:"id,omitempty" yaml:"id,omitempty"`
	Name        string `json:"name,omitempty" yaml:"name,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// DefaultReviewerCondition represents a default reviewer pull request condition.
type DefaultReviewerCondition struct {
	Id                int32                   `json:"id,omitempty" yaml:"id,omitempty"`
	RequiredApprovals int32                   `json:"requiredApprovals" yaml:"requiredApprovals"`
	Reviewers         []DefaultReviewerUser   `json:"reviewers,omitempty" yaml:"reviewers,omitempty"`
	ReviewerGroups    []DefaultReviewerGroup  `json:"reviewerGroups,omitempty" yaml:"reviewerGroups,omitempty"`
	SourceMatcher     *DefaultReviewerMatcher `json:"sourceMatcher,omitempty" yaml:"sourceMatcher,omitempty"`
	TargetMatcher     *DefaultReviewerMatcher `json:"targetMatcher,omitempty" yaml:"targetMatcher,omitempty"`
}

// ProjectDefaultReviewers groups default reviewer conditions for one project.
type ProjectDefaultReviewers struct {
	ProjectKey       string                     `json:"projectKey" yaml:"projectKey"`
	DefaultReviewers []DefaultReviewerCondition `json:"defaultReviewers" yaml:"defaultReviewers"`
}

// ProjectDefaultReviewerYaml is the input format for project default reviewer
// commands.
type ProjectDefaultReviewerYaml struct {
	Projects []ProjectDefaultReviewers `json:"projects" yaml:"projects"`
}

// Normalize sorts reviewers and reviewer groups into a deterministic order.
// Bitbucket treats both lists as unordered sets, so sorting avoids artificial
// differences when comparing conditions (for example in diff/apply).
func (c *DefaultReviewerCondition) Normalize() {
	sort.SliceStable(c.Reviewers, func(i, j int) bool {
		if c.Reviewers[i].Id != c.Reviewers[j].Id {
			return c.Reviewers[i].Id < c.Reviewers[j].Id
		}
		return c.Reviewers[i].Name < c.Reviewers[j].Name
	})
	sort.SliceStable(c.ReviewerGroups, func(i, j int) bool {
		if c.ReviewerGroups[i].Id != c.ReviewerGroups[j].Id {
			return c.ReviewerGroups[i].Id < c.ReviewerGroups[j].Id
		}
		if c.ReviewerGroups[i].Name != c.ReviewerGroups[j].Name {
			return c.ReviewerGroups[i].Name < c.ReviewerGroups[j].Name
		}
		return c.ReviewerGroups[i].Description < c.ReviewerGroups[j].Description
	})
}

// Validate checks common constraints required by the Bitbucket API.
func (c DefaultReviewerCondition) Validate(requireID bool) error {
	if requireID && c.Id <= 0 {
		return fmt.Errorf("id is required")
	}
	if c.Id < 0 {
		return fmt.Errorf("id must be positive")
	}
	if c.RequiredApprovals < 0 {
		return fmt.Errorf("requiredApprovals must be >= 0")
	}
	if err := c.SourceMatcher.Validate("sourceMatcher"); err != nil {
		return err
	}
	if err := c.TargetMatcher.Validate("targetMatcher"); err != nil {
		return err
	}
	for i, reviewer := range c.Reviewers {
		if reviewer.Id < 0 {
			return fmt.Errorf("reviewers[%d]: id must be positive", i)
		}
		if reviewer.Id == 0 && strings.TrimSpace(reviewer.Name) == "" {
			return fmt.Errorf("reviewers[%d]: id or name is required", i)
		}
	}
	for i, group := range c.ReviewerGroups {
		if group.Id < 0 {
			return fmt.Errorf("reviewerGroups[%d]: id must be positive", i)
		}
		if group.Id == 0 && strings.TrimSpace(group.Name) == "" {
			return fmt.Errorf("reviewerGroups[%d]: id or name is required", i)
		}
	}
	return nil
}

// Validate checks that the matcher has the fields required by the API.
func (m *DefaultReviewerMatcher) Validate(field string) error {
	if m == nil {
		return fmt.Errorf("%s is required", field)
	}
	if strings.TrimSpace(m.Id) == "" {
		return fmt.Errorf("%s.id is required", field)
	}
	if m.Type == nil || strings.TrimSpace(m.Type.Id) == "" {
		return fmt.Errorf("%s.type.id is required", field)
	}
	return nil
}
