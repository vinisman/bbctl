package defaultreviewer

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vinisman/bbctl/internal/bitbucket"
	"github.com/vinisman/bbctl/internal/models"
	"github.com/vinisman/bbctl/utils"
)

// DeleteDefaultReviewerCmd returns a command to delete repository default reviewer conditions.
func DeleteDefaultReviewerCmd() *cobra.Command {
	var input string
	var projectKey string
	var repositorySlug string
	var ids string

	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete default reviewers for repositories",
		Long:  "Delete default reviewer conditions from repositories by ID using flags or a YAML/JSON file.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if input != "" && (projectKey != "" || repositorySlug != "" || ids != "") {
				return fmt.Errorf("--input cannot be used together with --projectKey, --repositorySlug, or --ids")
			}
			if input == "" && (repositorySlug == "" || ids == "") {
				return fmt.Errorf("either --input or --repositorySlug and --ids must be provided")
			}

			var repos []models.ExtendedRepository
			if input != "" {
				var parsed models.RepositoryYaml
				if err := utils.ParseFile(input, &parsed); err != nil {
					return fmt.Errorf("failed to parse input file: %w", err)
				}
				if len(parsed.Repositories) == 0 {
					return fmt.Errorf("no repositories found in file %s", input)
				}
				for i, repo := range parsed.Repositories {
					if strings.TrimSpace(repo.ProjectKey) == "" {
						return fmt.Errorf("repositories[%d]: projectKey is required", i)
					}
					if strings.TrimSpace(repo.RepositorySlug) == "" {
						return fmt.Errorf("repositories[%d]: repositorySlug is required", i)
					}
					if repo.DefaultReviewers == nil {
						continue
					}
					for j, cond := range *repo.DefaultReviewers {
						if cond.Id <= 0 {
							return fmt.Errorf("repositories[%d]: defaultReviewers[%d]: id is required", i, j)
						}
					}
				}
				repos = parsed.Repositories
			} else {
				idList, err := parseIDs(ids)
				if err != nil {
					return err
				}
				if len(idList) == 0 {
					return fmt.Errorf("no valid default reviewer condition ids provided")
				}

				scopes, err := parseDeleteScopes(projectKey, repositorySlug)
				if err != nil {
					return err
				}
				for _, scope := range scopes {
					conditions := make([]models.DefaultReviewerCondition, 0, len(idList))
					for _, id := range idList {
						conditions = append(conditions, models.DefaultReviewerCondition{Id: id})
					}
					repos = append(repos, models.ExtendedRepository{
						ProjectKey:       scope.ProjectKey,
						RepositorySlug:   scope.RepositorySlug,
						DefaultReviewers: &conditions,
					})
				}
			}

			if err := validateDeleteConditions(repos); err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			if err := client.DeleteRepositoryDefaultReviewers(repos); err != nil {
				client.Logger.Error(err.Error())
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&input, "input", "i", "", `Path to YAML or JSON file with repositories and conditions to delete (use '-' to read from stdin)
Example:
repositories:
  - projectKey: DEV
    repositorySlug: my-repo
    defaultReviewers:
      - id: 123
`)
	cmd.Flags().StringVarP(&projectKey, "projectKey", "k", "", "Project key (optional if --repositorySlug is in <projectKey>/<repositorySlug> format)")
	cmd.Flags().StringVarP(&repositorySlug, "repositorySlug", "s", "", "Repository slug or repository identifiers in format <projectKey>/<repositorySlug>")
	cmd.Flags().StringVar(&ids, "ids", "", "Comma-separated list of default reviewer condition IDs to delete")

	return cmd
}

func parseIDs(ids string) ([]int32, error) {
	var result []int32
	for _, part := range strings.Split(ids, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 32)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid default reviewer condition id '%s'", part)
		}
		result = append(result, int32(id))
	}
	return result, nil
}

func parseDeleteScopes(projectKey, repositorySlug string) ([]models.ExtendedRepository, error) {
	if strings.TrimSpace(projectKey) != "" {
		if strings.TrimSpace(repositorySlug) == "" {
			return nil, fmt.Errorf("--repositorySlug is required when --projectKey is specified")
		}
		return []models.ExtendedRepository{{
			ProjectKey:     strings.TrimSpace(projectKey),
			RepositorySlug: strings.TrimSpace(repositorySlug),
		}}, nil
	}

	var scopes []models.ExtendedRepository
	for _, item := range strings.Split(repositorySlug, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "/", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return nil, fmt.Errorf("invalid repository identifier format: %s", item)
		}
		scopes = append(scopes, models.ExtendedRepository{
			ProjectKey:     strings.TrimSpace(parts[0]),
			RepositorySlug: strings.TrimSpace(parts[1]),
		})
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("no repositories specified")
	}
	return scopes, nil
}

func validateDeleteConditions(repos []models.ExtendedRepository) error {
	hasConditions := false
	for _, repo := range repos {
		if repo.DefaultReviewers == nil {
			continue
		}
		for _, cond := range *repo.DefaultReviewers {
			hasConditions = true
			if cond.Id <= 0 {
				return fmt.Errorf("%s/%s: id is required", repo.ProjectKey, repo.RepositorySlug)
			}
		}
	}
	if !hasConditions {
		return fmt.Errorf("no default reviewers defined for deletion")
	}
	return nil
}
