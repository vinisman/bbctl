package defaultreviewer

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vinisman/bbctl/internal/bitbucket"
	"github.com/vinisman/bbctl/internal/models"
	"github.com/vinisman/bbctl/utils"
)

// UpdateDefaultReviewerCmd returns a command to update project default reviewer conditions.
func UpdateDefaultReviewerCmd() *cobra.Command {
	var input string
	var output string

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update default reviewers for projects",
		Long:  "Update existing default reviewer conditions for pull requests at the project level by ID.",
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
			if err := validateProjectConditions(parsed.Projects, true); err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			updated, err := client.UpdateProjectDefaultReviewers(parsed.Projects)
			if err != nil {
				client.Logger.Error(err.Error())
			}

			if output != "" {
				return utils.PrintStructured("projects", updated, output, "")
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&input, "input", "i", "", `Path to YAML or JSON file or '-' to read from stdin.
Each condition must specify an id.
Example:
projects:
  - projectKey: DEMO
    defaultReviewers:
      - id: 123
        requiredApprovals: 1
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
