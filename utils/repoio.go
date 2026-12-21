package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/vinisman/bbctl/internal/models"
	openapi "github.com/vinisman/bitbucket-sdk-go/openapi"
	"gopkg.in/yaml.v3"
)

// WriteRepositoriesToFile writes repositories grouped by projectKey/repositorySlug to a file.
// The payload is wrapped under key "repositories". Format is controlled by the `format` argument (json|yaml).
// For each repository, both RequiredBuilds and Webhooks are merged across duplicates and de-duplicated by id.
func WriteRepositoriesToFile(path string, repos []models.ExtendedRepository, format string) error {
	grouped := GroupRepositories(repos)
	wrapper := map[string]interface{}{"repositories": grouped}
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

// GroupRepositories merges items for the same repo and deduplicates both required-builds and webhooks by id.
func GroupRepositories(repos []models.ExtendedRepository) []models.ExtendedRepository {
	repoMap := make(map[string]*models.ExtendedRepository)
	order := make([]string, 0)

	for _, r := range repos {
		key := r.ProjectKey + "/" + r.RepositorySlug
		entry, exists := repoMap[key]
		if !exists {
			copy := models.ExtendedRepository{ProjectKey: r.ProjectKey, RepositorySlug: r.RepositorySlug}
			// initialize empty slices for present kinds to avoid nil checks later
			if r.RequiredBuilds != nil {
				emptyRB := []openapi.RestRequiredBuildCondition{}
				copy.RequiredBuilds = &emptyRB
			}
			if r.Webhooks != nil {
				emptyWH := []openapi.RestWebhook{}
				copy.Webhooks = &emptyWH
			}
			if r.DefaultReviewers != nil {
				emptyDR := []models.DefaultReviewerCondition{}
				copy.DefaultReviewers = &emptyDR
			}
			repoMap[key] = &copy
			order = append(order, key)
			entry = &copy
		}
		// merge required builds
		if r.RequiredBuilds != nil && len(*r.RequiredBuilds) > 0 {
			if entry.RequiredBuilds == nil {
				empty := []openapi.RestRequiredBuildCondition{}
				entry.RequiredBuilds = &empty
			}
			*entry.RequiredBuilds = append(*entry.RequiredBuilds, (*r.RequiredBuilds)...)
		}
		// merge webhooks
		if r.Webhooks != nil && len(*r.Webhooks) > 0 {
			if entry.Webhooks == nil {
				empty := []openapi.RestWebhook{}
				entry.Webhooks = &empty
			}
			*entry.Webhooks = append(*entry.Webhooks, (*r.Webhooks)...)
		}
		// merge default reviewers
		if r.DefaultReviewers != nil && len(*r.DefaultReviewers) > 0 {
			if entry.DefaultReviewers == nil {
				empty := []models.DefaultReviewerCondition{}
				entry.DefaultReviewers = &empty
			}
			*entry.DefaultReviewers = append(*entry.DefaultReviewers, (*r.DefaultReviewers)...)
		}
	}

	// Deduplicate per repo
	for _, key := range order {
		entry := repoMap[key]
		// dedup required builds by id (int64)
		if entry.RequiredBuilds != nil && len(*entry.RequiredBuilds) > 0 {
			seen := make(map[int64]bool)
			dedup := make([]openapi.RestRequiredBuildCondition, 0, len(*entry.RequiredBuilds))
			for _, rb := range *entry.RequiredBuilds {
				if rb.Id != nil {
					if seen[*rb.Id] {
						continue
					}
					seen[*rb.Id] = true
				}
				dedup = append(dedup, rb)
			}
			*entry.RequiredBuilds = dedup
		}
		// dedup webhooks by id (int32)
		if entry.Webhooks != nil && len(*entry.Webhooks) > 0 {
			seen := make(map[int32]bool)
			dedup := make([]openapi.RestWebhook, 0, len(*entry.Webhooks))
			for _, wh := range *entry.Webhooks {
				if wh.Id != nil {
					if seen[*wh.Id] {
						continue
					}
					seen[*wh.Id] = true
				}
				dedup = append(dedup, wh)
			}
			*entry.Webhooks = dedup
		}
		// dedup default reviewers by id (int32)
		if entry.DefaultReviewers != nil && len(*entry.DefaultReviewers) > 0 {
			seen := make(map[int32]bool)
			dedup := make([]models.DefaultReviewerCondition, 0, len(*entry.DefaultReviewers))
			for _, dr := range *entry.DefaultReviewers {
				if dr.Id > 0 {
					if seen[dr.Id] {
						continue
					}
					seen[dr.Id] = true
				}
				dedup = append(dedup, dr)
			}
			*entry.DefaultReviewers = dedup
		}
	}

	out := make([]models.ExtendedRepository, 0, len(order))
	for _, key := range order {
		out = append(out, *repoMap[key])
	}
	return SortRepositoriesStable(out)
}

// SortRepositoriesStable returns a sorted copy of repositories ordered by projectKey,
// repositorySlug, and with inner collections sorted by id:
// - requiredBuilds[].id (int64) ascending, nil first
// - webhooks[].id (int32) ascending, nil first
func SortRepositoriesStable(repos []models.ExtendedRepository) []models.ExtendedRepository {
	// deep-ish copy
	out := make([]models.ExtendedRepository, 0, len(repos))
	for _, r := range repos {
		nr := models.ExtendedRepository{
			ProjectKey:     r.ProjectKey,
			RepositorySlug: r.RepositorySlug,
			DefaultBranch:  r.DefaultBranch,
			RestRepository: r.RestRepository,
			Manifest:       r.Manifest,
		}
		if r.RequiredBuilds != nil {
			dup := make([]openapi.RestRequiredBuildCondition, len(*r.RequiredBuilds))
			copy(dup, *r.RequiredBuilds)
			// sort by id (nil first)
			sort.Slice(dup, func(i, j int) bool {
				var li, lj int64
				if dup[i].Id != nil {
					li = *dup[i].Id
				} else {
					li = -1
				}
				if dup[j].Id != nil {
					lj = *dup[j].Id
				} else {
					lj = -1
				}
				return li < lj
			})
			nr.RequiredBuilds = &dup
		}
		if r.Webhooks != nil {
			dup := make([]openapi.RestWebhook, len(*r.Webhooks))
			copy(dup, *r.Webhooks)
			// sort by id (nil first)
			sort.Slice(dup, func(i, j int) bool {
				var li, lj int64
				if dup[i].Id != nil {
					li = int64(*dup[i].Id)
				} else {
					li = -1
				}
				if dup[j].Id != nil {
					lj = int64(*dup[j].Id)
				} else {
					lj = -1
				}
				return li < lj
			})
			nr.Webhooks = &dup
		}
		if r.DefaultReviewers != nil {
			dup := copyAndSortDefaultReviewerConditions(*r.DefaultReviewers)
			nr.DefaultReviewers = &dup
		}
		out = append(out, nr)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProjectKey == out[j].ProjectKey {
			return out[i].RepositorySlug < out[j].RepositorySlug
		}
		return out[i].ProjectKey < out[j].ProjectKey
	})
	return out
}

// ParseRepositoriesFromArgs parses repositories from either repoIdent (comma-separated project/repo) or input file/stdin.
// If input is provided, it takes precedence. Returns error if neither is provided.
func ParseRepositoriesFromArgs(repoIdent, input string) ([]models.ExtendedRepository, error) {
	var repos []models.ExtendedRepository
	if input != "" {
		var parsed models.RepositoryYaml
		if err := ParseFile(input, &parsed); err != nil {
			return nil, err
		}
		return parsed.Repositories, nil
	}
	if repoIdent == "" {
		return nil, fmt.Errorf("please specify --input or --repositorySlug")
	}
	items := strings.Split(repoIdent, ",")
	for _, item := range items {
		item = strings.TrimSpace(item)
		parts := strings.SplitN(item, "/", 2)
		if len(parts) != 2 || parts[1] == "" {
			return nil, fmt.Errorf("invalid repository identifier format: %s", item)
		}
		repos = append(repos, models.ExtendedRepository{
			ProjectKey:     parts[0],
			RepositorySlug: parts[1],
		})
	}
	return repos, nil
}
