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

// CreateDefaultReviewerCmd returns a command to create project default reviewer conditions.
func CreateDefaultReviewerCmd() *cobra.Command {
	var input string
	var output string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create default reviewers for projects",
		Long:  "Create default reviewer conditions for pull requests at the project level from a YAML/JSON file.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if input == "" {
				return fmt.Errorf("--input is required")
			}
			if output != "" && output != "yaml" && output != "json" {
				return fmt.Errorf("invalid output format: %s, allowed values: yaml, json", output)
			}

			var parsed models.ProjectDefaultReviewerYaml
			if err := utils.ParseFile(input, &parsed); err != nil {
				return fmt.Errorf("failed to parse input file: %w", err)
			}
			if err := validateProjectConditions(parsed.Projects, false); err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			updatedProjects, err := client.CreateProjectDefaultReviewers(parsed.Projects)
			if err != nil {
				client.Logger.Error(err.Error())
			}

			if output != "" {
				return utils.PrintStructured("projects", updatedProjects, output, "")
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&input, "input", "i", "", `Path to YAML or JSON file or '-' to read from stdin
Example:
projects:
  - projectKey: DEMO
    defaultReviewers:
      - requiredApprovals: 1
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

func validateProjectConditions(projects []models.ProjectDefaultReviewers, requireID bool) error {
	if len(projects) == 0 {
		return fmt.Errorf("no projects found in file")
	}

	hasConditions := false
	for i, project := range projects {
		if strings.TrimSpace(project.ProjectKey) == "" {
			return fmt.Errorf("projects[%d]: projectKey is required", i)
		}
		for j, cond := range project.DefaultReviewers {
			hasConditions = true
			if err := cond.Validate(requireID); err != nil {
				return fmt.Errorf("projects[%d] (%s): defaultReviewers[%d]: %w", i, project.ProjectKey, j, err)
			}
		}
	}
	if !hasConditions {
		return fmt.Errorf("no default reviewers defined in file")
	}
	return nil
}
