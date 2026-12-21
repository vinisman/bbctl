package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vinisman/bbctl/internal/models"
	"gopkg.in/yaml.v3"
)

// BuildProjectMapsAndKeys builds source/target maps keyed by projectKey
// and returns the union of keys in insertion order.
func BuildProjectMapsAndKeys(src, tgt []models.ProjectDefaultReviewers) (map[string]models.ProjectDefaultReviewers, map[string]models.ProjectDefaultReviewers, []string) {
	sourceMap := map[string]models.ProjectDefaultReviewers{}
	targetMap := map[string]models.ProjectDefaultReviewers{}

	keysMap := map[string]struct{}{}
	keys := []string{}

	for _, p := range src {
		key := p.ProjectKey
		sourceMap[key] = p
		if _, ok := keysMap[key]; !ok {
			keysMap[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	for _, p := range tgt {
		key := p.ProjectKey
		targetMap[key] = p
		if _, ok := keysMap[key]; !ok {
			keysMap[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	return sourceMap, targetMap, keys
}

// ProjectItemOps defines how to access, identify, and compare project-scoped items.
type ProjectItemOps[T any, ID comparable] struct {
	GetItems func(models.ProjectDefaultReviewers) []T
	SetItems func(*models.ProjectDefaultReviewers, []T)
	GetID    func(T) (ID, bool)
	Equal    func(T, T) bool
}

// GenerateProjectDiff builds a generic project-level diff using the provided item ops.
func GenerateProjectDiff[T any, ID comparable](src, tgt []models.ProjectDefaultReviewers, ops ProjectItemOps[T, ID]) (*models.ProjectDiff, error) {
	diff := &models.ProjectDiff{
		Create: []models.ProjectDefaultReviewers{},
		Update: []models.ProjectDefaultReviewers{},
		Delete: []models.ProjectDefaultReviewers{},
	}

	sourceMap, targetMap, keys := BuildProjectMapsAndKeys(src, tgt)
	warnDuplicateProjectKeys("source", src)
	warnDuplicateProjectKeys("target", tgt)

	for _, key := range keys {
		sourceProject, inS := sourceMap[key]
		targetProject, inT := targetMap[key]

		if !inS {
			items := ops.GetItems(targetProject)
			if len(items) > 0 {
				p := models.ProjectDefaultReviewers{ProjectKey: targetProject.ProjectKey}
				ops.SetItems(&p, items)
				diff.Create = append(diff.Create, p)
			}
			continue
		}
		if !inT {
			items := ops.GetItems(sourceProject)
			if len(items) > 0 {
				p := models.ProjectDefaultReviewers{ProjectKey: sourceProject.ProjectKey}
				ops.SetItems(&p, items)
				diff.Delete = append(diff.Delete, p)
			}
			continue
		}

		create, update, del := DiffProjectItems(sourceProject, targetProject, ops)
		if len(create) > 0 {
			p := models.ProjectDefaultReviewers{ProjectKey: targetProject.ProjectKey}
			ops.SetItems(&p, create)
			diff.Create = append(diff.Create, p)
		}
		if len(update) > 0 {
			p := models.ProjectDefaultReviewers{ProjectKey: targetProject.ProjectKey}
			ops.SetItems(&p, update)
			diff.Update = append(diff.Update, p)
		}
		if len(del) > 0 {
			p := models.ProjectDefaultReviewers{ProjectKey: sourceProject.ProjectKey}
			ops.SetItems(&p, del)
			diff.Delete = append(diff.Delete, p)
		}
	}

	return diff, nil
}

// DiffProjectItems computes create/update/delete sets between two projects for a given item type.
func DiffProjectItems[T any, ID comparable](sourceProject, targetProject models.ProjectDefaultReviewers, ops ProjectItemOps[T, ID]) (create []T, update []T, delete_ []T) {
	srcItems := ops.GetItems(sourceProject)
	tgtItems := ops.GetItems(targetProject)
	warnDuplicateRepoItemIDs("source "+sourceProject.ProjectKey, srcItems, ops.GetID)
	warnDuplicateRepoItemIDs("target "+targetProject.ProjectKey, tgtItems, ops.GetID)

	srcByID := map[ID]T{}
	tgtByID := map[ID]T{}

	for _, it := range srcItems {
		if id, ok := ops.GetID(it); ok {
			srcByID[id] = it
		}
	}
	for _, it := range tgtItems {
		if id, ok := ops.GetID(it); ok {
			tgtByID[id] = it
		}
	}

	// delete: IDs present in source but not in target (deterministic: source order)
	delSeen := map[ID]bool{}
	for _, it := range srcItems {
		id, ok := ops.GetID(it)
		if !ok {
			continue
		}
		if _, inTarget := tgtByID[id]; !inTarget && !delSeen[id] {
			delSeen[id] = true
			delete_ = append(delete_, srcByID[id])
		}
	}

	// create: items in target without ID + IDs present in target but not in source
	for _, it := range tgtItems {
		id, ok := ops.GetID(it)
		if !ok {
			create = append(create, it)
			continue
		}
		if _, inSource := srcByID[id]; !inSource {
			create = append(create, it)
		}
	}

	// update: IDs present in both but with differences (deterministic: target order)
	updSeen := map[ID]bool{}
	for _, it := range tgtItems {
		id, ok := ops.GetID(it)
		if !ok || updSeen[id] {
			continue
		}
		updSeen[id] = true
		if src, exists := srcByID[id]; exists {
			tgt := tgtByID[id]
			if !ops.Equal(src, tgt) {
				update = append(update, tgt)
			}
		}
	}

	return create, update, delete_
}

func warnDuplicateProjectKeys(label string, projects []models.ProjectDefaultReviewers) {
	seen := map[string]bool{}
	for _, p := range projects {
		if seen[p.ProjectKey] {
			Warnf("%s: duplicate project entry for %s (last one wins)", label, p.ProjectKey)
		}
		seen[p.ProjectKey] = true
	}
}

// ForceUpdateProjectBySourceIDs selects from target all items whose IDs are present in source for the same project.
func ForceUpdateProjectBySourceIDs[T any, ID comparable](source, target []models.ProjectDefaultReviewers, ops ProjectItemOps[T, ID]) []models.ProjectDefaultReviewers {
	sourceIDs := map[string]map[ID]struct{}{}
	for _, p := range source {
		ids := map[ID]struct{}{}
		for _, it := range ops.GetItems(p) {
			if id, ok := ops.GetID(it); ok {
				ids[id] = struct{}{}
			}
		}
		sourceIDs[p.ProjectKey] = ids
	}

	forced := []models.ProjectDefaultReviewers{}
	for _, p := range target {
		ids := sourceIDs[p.ProjectKey]
		if len(ids) == 0 {
			continue
		}
		selected := []T{}
		for _, it := range ops.GetItems(p) {
			if id, ok := ops.GetID(it); ok {
				if _, ok2 := ids[id]; ok2 {
					selected = append(selected, it)
				}
			}
		}
		if len(selected) > 0 {
			pp := models.ProjectDefaultReviewers{ProjectKey: p.ProjectKey}
			ops.SetItems(&pp, selected)
			forced = append(forced, pp)
		}
	}
	return forced
}

// BuildProjectRollbackPlan constructs a rollback plan based on source state and diff result.
func BuildProjectRollbackPlan[T any, ID comparable](source []models.ProjectDefaultReviewers, diff models.ProjectDiff, updated, created []models.ProjectDefaultReviewers, ops ProjectItemOps[T, ID]) *models.ProjectRollbackPlan {
	srcIdx := map[string]map[ID]T{}
	for _, p := range source {
		m := map[ID]T{}
		for _, it := range ops.GetItems(p) {
			if id, ok := ops.GetID(it); ok {
				m[id] = it
			}
		}
		srcIdx[p.ProjectKey] = m
	}

	revert := []models.ProjectDefaultReviewers{}
	for _, p := range diff.Update {
		sel := []T{}
		for _, it := range ops.GetItems(p) {
			if id, ok := ops.GetID(it); ok {
				if srcIt, ok2 := srcIdx[p.ProjectKey][id]; ok2 {
					sel = append(sel, srcIt)
				}
			}
		}
		if len(sel) > 0 {
			pp := models.ProjectDefaultReviewers{ProjectKey: p.ProjectKey}
			ops.SetItems(&pp, sel)
			revert = append(revert, pp)
		}
	}

	del := []models.ProjectDefaultReviewers{}
	for _, p := range created {
		sel := []T{}
		for _, it := range ops.GetItems(p) {
			if _, ok := ops.GetID(it); ok {
				sel = append(sel, it)
			}
		}
		if len(sel) > 0 {
			pp := models.ProjectDefaultReviewers{ProjectKey: p.ProjectKey}
			ops.SetItems(&pp, sel)
			del = append(del, pp)
		}
	}

	create := []models.ProjectDefaultReviewers{}
	if len(diff.Delete) > 0 {
		create = append(create, diff.Delete...)
	}

	return &models.ProjectRollbackPlan{Delete: del, Update: revert, Create: create}
}

// copyAndSortDefaultReviewerConditions deep-copies conditions, normalizes
// reviewers/groups and orders conditions by id.
func copyAndSortDefaultReviewerConditions(in []models.DefaultReviewerCondition) []models.DefaultReviewerCondition {
	out := make([]models.DefaultReviewerCondition, len(in))
	for i, cond := range in {
		c := cond
		c.Reviewers = append([]models.DefaultReviewerUser(nil), cond.Reviewers...)
		c.ReviewerGroups = append([]models.DefaultReviewerGroup(nil), cond.ReviewerGroups...)
		c.Normalize()
		out[i] = c
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Id < out[j].Id
	})
	return out
}

// SortProjectDefaultReviewersStable returns a sorted copy ordered by projectKey
// and defaultReviewers[].id, with reviewers/groups normalized.
func SortProjectDefaultReviewersStable(projects []models.ProjectDefaultReviewers) []models.ProjectDefaultReviewers {
	out := make([]models.ProjectDefaultReviewers, 0, len(projects))
	for _, p := range projects {
		np := models.ProjectDefaultReviewers{ProjectKey: p.ProjectKey}
		if p.DefaultReviewers != nil {
			np.DefaultReviewers = copyAndSortDefaultReviewerConditions(p.DefaultReviewers)
		}
		out = append(out, np)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ProjectKey < out[j].ProjectKey
	})
	return out
}

// GroupProjectDefaultReviewers merges default reviewer conditions for the same
// project, deduplicating conditions by id, and returns a sorted copy.
func GroupProjectDefaultReviewers(projects []models.ProjectDefaultReviewers) []models.ProjectDefaultReviewers {
	projectMap := make(map[string]*models.ProjectDefaultReviewers)
	order := make([]string, 0)

	for _, p := range projects {
		entry, exists := projectMap[p.ProjectKey]
		if !exists {
			copy := models.ProjectDefaultReviewers{ProjectKey: p.ProjectKey}
			if p.DefaultReviewers != nil {
				copy.DefaultReviewers = []models.DefaultReviewerCondition{}
			}
			projectMap[p.ProjectKey] = &copy
			order = append(order, p.ProjectKey)
			entry = &copy
		}
		if p.DefaultReviewers != nil && len(p.DefaultReviewers) > 0 {
			if entry.DefaultReviewers == nil {
				entry.DefaultReviewers = []models.DefaultReviewerCondition{}
			}
			entry.DefaultReviewers = append(entry.DefaultReviewers, p.DefaultReviewers...)
		}
	}

	for _, key := range order {
		entry := projectMap[key]
		if len(entry.DefaultReviewers) == 0 {
			continue
		}
		seen := map[int32]bool{}
		dedup := make([]models.DefaultReviewerCondition, 0, len(entry.DefaultReviewers))
		for _, cond := range entry.DefaultReviewers {
			if cond.Id > 0 {
				if seen[cond.Id] {
					continue
				}
				seen[cond.Id] = true
			}
			dedup = append(dedup, cond)
		}
		entry.DefaultReviewers = dedup
	}

	out := make([]models.ProjectDefaultReviewers, 0, len(order))
	for _, key := range order {
		out = append(out, *projectMap[key])
	}
	return SortProjectDefaultReviewersStable(out)
}

// WriteProjectsToFile writes project default reviewer conditions grouped by projectKey.
func WriteProjectsToFile(path string, projects []models.ProjectDefaultReviewers, format string) error {
	grouped := GroupProjectDefaultReviewers(projects)
	wrapper := map[string]interface{}{"projects": grouped}
	var data []byte
	var err error
	switch strings.ToLower(format) {
	case "yaml", "yml":
		data, err = yaml.Marshal(wrapper)
	default:
		data, err = json.MarshalIndent(wrapper, "", "  ")
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// WriteProjectRollbackPlan writes a project rollback plan to file in json or yaml.
func WriteProjectRollbackPlan(path, format string, plan *models.ProjectRollbackPlan) error {
	sorted := &models.ProjectRollbackPlan{
		Delete: SortProjectDefaultReviewersStable(plan.Delete),
		Update: SortProjectDefaultReviewersStable(plan.Update),
		Create: SortProjectDefaultReviewersStable(plan.Create),
	}
	wrapper := map[string]interface{}{"rollback": sorted}
	var data []byte
	var err error
	switch strings.ToLower(format) {
	case "yaml", "yml":
		data, err = yaml.Marshal(wrapper)
	default:
		data, err = json.MarshalIndent(wrapper, "", "  ")
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// ReadProjectRollbackPlan reads a project rollback plan from JSON or YAML file.
func ReadProjectRollbackPlan(path string) (*models.ProjectRollbackPlan, error) {
	cleanPath := filepath.Clean(path)
	if strings.Contains(cleanPath, "..") {
		return nil, fmt.Errorf("invalid file path: directory traversal detected")
	}

	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, err
	}
	var wrapper struct {
		Rollback models.ProjectRollbackPlan `json:"rollback" yaml:"rollback"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		if err2 := yaml.Unmarshal(raw, &wrapper); err2 != nil {
			return nil, err
		}
	}
	return &wrapper.Rollback, nil
}
