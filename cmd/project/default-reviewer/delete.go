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

// DeleteDefaultReviewerCmd returns a command to delete project default reviewer conditions.
func DeleteDefaultReviewerCmd() *cobra.Command {
	var input string
	var projectKey string
	var ids string

	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete default reviewers for projects",
		Long:  "Delete default reviewer conditions from projects by ID using flags or a YAML/JSON file.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if input != "" && (projectKey != "" || ids != "") {
				return fmt.Errorf("--input cannot be used together with --projectKey or --ids")
			}
			if input == "" && (projectKey == "" || ids == "") {
				return fmt.Errorf("either --input or --projectKey and --ids must be provided")
			}

			var projects []models.ProjectDefaultReviewers
			if input != "" {
				var parsed models.ProjectDefaultReviewerYaml
				if err := utils.ParseFile(input, &parsed); err != nil {
					return fmt.Errorf("failed to parse input file: %w", err)
				}
				if len(parsed.Projects) == 0 {
					return fmt.Errorf("no projects found in file %s", input)
				}
				for i, project := range parsed.Projects {
					if strings.TrimSpace(project.ProjectKey) == "" {
						return fmt.Errorf("projects[%d]: projectKey is required", i)
					}
					for j, cond := range project.DefaultReviewers {
						if cond.Id <= 0 {
							return fmt.Errorf("projects[%d]: defaultReviewers[%d]: id is required", i, j)
						}
					}
				}
				projects = parsed.Projects
			} else {
				idList, err := parseIDs(ids)
				if err != nil {
					return err
				}
				if len(idList) == 0 {
					return fmt.Errorf("no valid default reviewer condition ids provided")
				}

				conditions := make([]models.DefaultReviewerCondition, 0, len(idList))
				for _, id := range idList {
					conditions = append(conditions, models.DefaultReviewerCondition{Id: id})
				}
				for _, key := range strings.Split(projectKey, ",") {
					key = strings.TrimSpace(key)
					if key == "" {
						continue
					}
					projects = append(projects, models.ProjectDefaultReviewers{
						ProjectKey:       key,
						DefaultReviewers: conditions,
					})
				}
				if len(projects) == 0 {
					return fmt.Errorf("no projects specified")
				}
			}

			if err := validateDeleteConditions(projects); err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			if err := client.DeleteProjectDefaultReviewers(projects); err != nil {
				client.Logger.Error(err.Error())
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&input, "input", "i", "", `Path to YAML or JSON file with projects and conditions to delete (use '-' to read from stdin)
Example:
projects:
  - projectKey: DEMO
    defaultReviewers:
      - id: 123
`)
	cmd.Flags().StringVarP(&projectKey, "projectKey", "k", "", "Project key, multiple projects can be comma-separated")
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

func validateDeleteConditions(projects []models.ProjectDefaultReviewers) error {
	hasConditions := false
	for _, project := range projects {
		for _, cond := range project.DefaultReviewers {
			hasConditions = true
			if cond.Id <= 0 {
				return fmt.Errorf("%s: id is required", project.ProjectKey)
			}
		}
	}
	if !hasConditions {
		return fmt.Errorf("no default reviewers defined for deletion")
	}
	return nil
}
