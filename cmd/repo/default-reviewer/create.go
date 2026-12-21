package defaultreviewer

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vinisman/bbctl/internal/bitbucket"
	"github.com/vinisman/bbctl/internal/models"
	"github.com/vinisman/bbctl/utils"
)

// CreateDefaultReviewerCmd returns a command to create repository default reviewer conditions.
func CreateDefaultReviewerCmd() *cobra.Command {
	var input string
	var output string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create default reviewers for repositories",
		Long:  "Create default reviewer conditions for pull requests in Bitbucket repositories from a YAML/JSON file.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if input == "" {
				return fmt.Errorf("--input is required")
			}
			if output != "" && output != "yaml" && output != "json" {
				return fmt.Errorf("invalid output format: %s, allowed values: yaml, json", output)
			}

			var parsed models.RepositoryYaml
			if err := utils.ParseFile(input, &parsed); err != nil {
				return fmt.Errorf("failed to parse input file: %w", err)
			}
			if err := validateRepositoryConditions(parsed.Repositories, false); err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			updatedRepos, err := client.CreateRepositoryDefaultReviewers(parsed.Repositories)
			if err != nil {
				client.Logger.Error(err.Error())
			}

			if output != "" {
				return utils.PrintStructured("repositories", updatedRepos, output, "")
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&input, "input", "i", "", `Path to YAML or JSON file or '-' to read from stdin
Example:
repositories:
  - projectKey: DEV
    repositorySlug: my-repo
    defaultReviewers:
      - requiredApprovals: 2
        reviewers:
          - name: admin
        reviewerGroups:
          - name: developers
        sourceMatcher:
          id: "feature/*"
          displayId: "feature/*"
          type:
            id: "PATTERN"
        targetMatcher:
          id: "refs/heads/main"
          displayId: "main"
          type:
            id: "BRANCH"
`)
	cmd.Flags().StringVarP(&output, "output", "o", "", "Optional output format: yaml or json")

	return cmd
}

func validateRepositoryConditions(repos []models.ExtendedRepository, requireID bool) error {
	if len(repos) == 0 {
		return fmt.Errorf("no repositories found in file")
	}

	hasConditions := false
	for i, repo := range repos {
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
			hasConditions = true
			if err := cond.Validate(requireID); err != nil {
				return fmt.Errorf("repositories[%d] (%s/%s): defaultReviewers[%d]: %w", i, repo.ProjectKey, repo.RepositorySlug, j, err)
			}
		}
	}
	if !hasConditions {
		return fmt.Errorf("no default reviewers defined in file")
	}
	return nil
}
