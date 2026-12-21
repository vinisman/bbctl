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

// GetDefaultReviewerCmd returns a command to list default reviewer conditions for projects.
func GetDefaultReviewerCmd() *cobra.Command {
	var (
		projectKeys string
		input       string
		output      string
	)
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get default reviewers for projects",
		Long:  "Get default reviewer conditions configured for the specified projects.",
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := parseProjectScopes(input, projectKeys)
			if err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			values, err := client.GetProjectDefaultReviewers(projects)
			if err != nil {
				client.Logger.Error(err.Error())
				return nil
			}

			return utils.PrintStructured("projects", values, output,
				"projectKey,defaultReviewers.id,defaultReviewers.requiredApprovals,defaultReviewers.reviewers,defaultReviewers.reviewerGroups")
		},
	}

	cmd.Flags().StringVarP(&projectKeys, "projectKey", "k", "", "Project keys, multiple projects can be comma-separated")
	cmd.Flags().StringVarP(&input, "input", "i", "", `Input YAML or JSON file or '-' for stdin containing projects
Example:
projects:
  - projectKey: DEMO
	`)
	cmd.Flags().StringVarP(&output, "output", "o", "plain", "Output format: plain|yaml|json")

	return cmd
}

func parseProjectScopes(input, projectKeys string) ([]models.ProjectDefaultReviewers, error) {
	if input != "" && projectKeys != "" {
		return nil, fmt.Errorf("--input cannot be used together with --projectKey")
	}

	if input != "" {
		var parsed models.ProjectDefaultReviewerYaml
		if err := utils.ParseFile(input, &parsed); err != nil {
			return nil, fmt.Errorf("failed to parse input file: %w", err)
		}
		if len(parsed.Projects) == 0 {
			return nil, fmt.Errorf("no projects found in file %s", input)
		}
		for i, project := range parsed.Projects {
			if strings.TrimSpace(project.ProjectKey) == "" {
				return nil, fmt.Errorf("projects[%d]: projectKey is required", i)
			}
		}
		return parsed.Projects, nil
	}

	if strings.TrimSpace(projectKeys) == "" {
		return nil, fmt.Errorf("please specify --projectKey or --input")
	}

	var projects []models.ProjectDefaultReviewers
	for _, key := range strings.Split(projectKeys, ",") {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		projects = append(projects, models.ProjectDefaultReviewers{ProjectKey: key})
	}
	if len(projects) == 0 {
		return nil, fmt.Errorf("no projects specified")
	}
	return projects, nil
}
