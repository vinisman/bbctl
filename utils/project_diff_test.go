package utils

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinisman/bbctl/internal/models"
)

func dr(id int32, approvals int32) models.DefaultReviewerCondition {
	return models.DefaultReviewerCondition{
		Id:                id,
		RequiredApprovals: approvals,
		SourceMatcher:     &models.DefaultReviewerMatcher{Id: "feature/*", Type: &models.DefaultReviewerMatcherType{Id: "PATTERN"}},
		TargetMatcher:     &models.DefaultReviewerMatcher{Id: "refs/heads/main", Type: &models.DefaultReviewerMatcherType{Id: "BRANCH"}},
	}
}

func drProject(key string, items ...models.DefaultReviewerCondition) models.ProjectDefaultReviewers {
	return models.ProjectDefaultReviewers{ProjectKey: key, DefaultReviewers: items}
}

func testProjectDROps() ProjectItemOps[models.DefaultReviewerCondition, int32] {
	return ProjectItemOps[models.DefaultReviewerCondition, int32]{
		GetItems: func(p models.ProjectDefaultReviewers) []models.DefaultReviewerCondition {
			return p.DefaultReviewers
		},
		SetItems: func(p *models.ProjectDefaultReviewers, items []models.DefaultReviewerCondition) {
			p.DefaultReviewers = items
		},
		GetID: func(it models.DefaultReviewerCondition) (int32, bool) {
			if it.Id <= 0 {
				return 0, false
			}
			return it.Id, true
		},
		Equal: func(a, b models.DefaultReviewerCondition) bool {
			return a.RequiredApprovals == b.RequiredApprovals
		},
	}
}

func TestGenerateProjectDiff(t *testing.T) {
	src := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 1), dr(2, 1)),
		drProject("OPS", dr(5, 1)),
	}
	tgt := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 2), dr(3, 1), dr(0, 1)),
		drProject("NEW", dr(9, 1)),
	}

	diff, err := GenerateProjectDiff(src, tgt, testProjectDROps())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(diff.Create) != 2 || len(diff.Create[0].DefaultReviewers) != 2 || len(diff.Create[1].DefaultReviewers) != 1 {
		t.Fatalf("unexpected create: %+v", diff.Create)
	}
	if len(diff.Update) != 1 || len(diff.Update[0].DefaultReviewers) != 1 || diff.Update[0].DefaultReviewers[0].Id != 1 {
		t.Fatalf("unexpected update: %+v", diff.Update)
	}
	if len(diff.Delete) != 2 {
		t.Fatalf("unexpected delete: %+v", diff.Delete)
	}
}

func TestForceUpdateProjectBySourceIDs(t *testing.T) {
	src := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 1), dr(2, 1)),
	}
	tgt := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 2), dr(3, 1)),
		drProject("OPS", dr(1, 1)),
	}

	forced := ForceUpdateProjectBySourceIDs(src, tgt, testProjectDROps())
	if len(forced) != 1 || len(forced[0].DefaultReviewers) != 1 || forced[0].DefaultReviewers[0].Id != 1 {
		t.Fatalf("unexpected forced projects: %+v", forced)
	}
}

func TestBuildProjectRollbackPlan(t *testing.T) {
	src := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 1), dr(3, 1)),
	}
	diff := models.ProjectDiff{
		Update: []models.ProjectDefaultReviewers{drProject("DEMO", dr(1, 2))},
		Delete: []models.ProjectDefaultReviewers{drProject("DEMO", dr(3, 1))},
	}
	updated := []models.ProjectDefaultReviewers{drProject("DEMO", dr(1, 2))}
	created := []models.ProjectDefaultReviewers{drProject("DEMO", dr(2, 1))}

	plan := BuildProjectRollbackPlan(src, diff, updated, created, testProjectDROps())
	if len(plan.Update) != 1 || plan.Update[0].DefaultReviewers[0].RequiredApprovals != 1 {
		t.Fatalf("unexpected rollback update: %+v", plan.Update)
	}
	if len(plan.Delete) != 1 || plan.Delete[0].DefaultReviewers[0].Id != 2 {
		t.Fatalf("unexpected rollback delete: %+v", plan.Delete)
	}
	if len(plan.Create) != 1 || plan.Create[0].DefaultReviewers[0].Id != 3 {
		t.Fatalf("unexpected rollback create: %+v", plan.Create)
	}
}

func TestProjectRollbackPlanRoundTrip(t *testing.T) {
	plan := &models.ProjectRollbackPlan{
		Delete: []models.ProjectDefaultReviewers{drProject("B", dr(2, 1))},
		Update: []models.ProjectDefaultReviewers{drProject("A", dr(1, 2))},
		Create: []models.ProjectDefaultReviewers{drProject("A", dr(3, 1))},
	}
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "rollback."+format)
			if err := WriteProjectRollbackPlan(path, format, plan); err != nil {
				t.Fatalf("WriteProjectRollbackPlan: %v", err)
			}
			got, err := ReadProjectRollbackPlan(path)
			if err != nil {
				t.Fatalf("ReadProjectRollbackPlan: %v", err)
			}
			if len(got.Delete) != 1 || len(got.Update) != 1 || len(got.Create) != 1 {
				t.Fatalf("unexpected plan: %+v", got)
			}
			if got.Update[0].DefaultReviewers[0].Id != 1 {
				t.Fatalf("unexpected update condition: %+v", got.Update)
			}
		})
	}
}

func TestReadProjectRollbackPlan_RejectsTraversal(t *testing.T) {
	if _, err := ReadProjectRollbackPlan("../rollback.json"); err == nil {
		t.Fatal("expected directory traversal error")
	}
}

func TestWriteProjectsToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.json")
	projects := []models.ProjectDefaultReviewers{
		drProject("DEMO", dr(1, 1)),
		drProject("DEMO", dr(1, 2), dr(2, 1)),
	}
	if err := WriteProjectsToFile(path, projects, "json"); err != nil {
		t.Fatalf("WriteProjectsToFile: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var wrapper struct {
		Projects []models.ProjectDefaultReviewers `json:"projects"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(wrapper.Projects) != 1 || len(wrapper.Projects[0].DefaultReviewers) != 2 {
		t.Fatalf("unexpected payload: %+v", wrapper.Projects)
	}
	first := wrapper.Projects[0].DefaultReviewers[0]
	second := wrapper.Projects[0].DefaultReviewers[1]
	if first.Id != 1 || first.RequiredApprovals != 1 || second.Id != 2 {
		t.Fatalf("duplicate id was not deduplicated correctly: %+v", wrapper.Projects[0].DefaultReviewers)
	}
}

func TestGroupRepositoriesPreservesDefaultReviewers(t *testing.T) {
	repos := []models.ExtendedRepository{
		{ProjectKey: "DEMO", RepositorySlug: "app", DefaultReviewers: &[]models.DefaultReviewerCondition{dr(2, 1), dr(1, 1)}},
		{ProjectKey: "DEMO", RepositorySlug: "app", DefaultReviewers: &[]models.DefaultReviewerCondition{dr(1, 2), dr(3, 1)}},
	}

	got := GroupRepositories(repos)
	if len(got) != 1 || got[0].DefaultReviewers == nil || len(*got[0].DefaultReviewers) != 3 {
		t.Fatalf("unexpected grouped repositories: %+v", got)
	}
	conditions := *got[0].DefaultReviewers
	for i, wantID := range []int32{1, 2, 3} {
		if conditions[i].Id != wantID {
			t.Fatalf("conditions[%d].Id = %d, want %d", i, conditions[i].Id, wantID)
		}
	}
	if conditions[0].RequiredApprovals != 1 {
		t.Fatalf("duplicate condition was not deduplicated by first occurrence: %+v", conditions[0])
	}
}
