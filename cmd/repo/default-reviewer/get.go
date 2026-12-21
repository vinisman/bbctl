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

// GetDefaultReviewerCmd returns a command to list default reviewer conditions for repositories.
func GetDefaultReviewerCmd() *cobra.Command {
	var (
		repositorySlug string
		output         string
		input          string
	)
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get default reviewers for repositories",
		Long:  "Get default reviewer conditions configured for the specified repositories.",
		RunE: func(cmd *cobra.Command, args []string) error {
			repos, err := parseRepositoryScopes(input, repositorySlug)
			if err != nil {
				return err
			}

			client, err := bitbucket.NewClient(context.Background())
			if err != nil {
				return err
			}

			values, err := client.GetRepositoryDefaultReviewers(repos)
			if err != nil {
				client.Logger.Error(err.Error())
				return nil
			}

			return utils.PrintStructured("repositories", values, output,
				"projectKey,repositorySlug,defaultReviewers.id,defaultReviewers.requiredApprovals,defaultReviewers.reviewers,defaultReviewers.reviewerGroups")
		},
	}

	cmd.Flags().StringVarP(&repositorySlug, "repositorySlug", "s", "", "Repository identifiers in format <projectKey>/<repositorySlug>, multiple repositories can be comma-separated")
	cmd.Flags().StringVarP(&input, "input", "i", "", `Input YAML or JSON file or '-' for stdin containing repositories
Example:
repositories:
  - projectKey: DEV
    repositorySlug: my-repo
	`)
	cmd.Flags().StringVarP(&output, "output", "o", "plain", "Output format: plain|yaml|json")

	return cmd
}

func parseRepositoryScopes(input, repositorySlug string) ([]models.ExtendedRepository, error) {
	if input != "" && repositorySlug != "" {
		return nil, fmt.Errorf("--input cannot be used together with --repositorySlug")
	}

	if input != "" {
		var parsed models.RepositoryYaml
		if err := utils.ParseFile(input, &parsed); err != nil {
			return nil, fmt.Errorf("failed to parse input file: %w", err)
		}
		if len(parsed.Repositories) == 0 {
			return nil, fmt.Errorf("no repositories found in file %s", input)
		}
		for i, repo := range parsed.Repositories {
			if strings.TrimSpace(repo.ProjectKey) == "" {
				return nil, fmt.Errorf("repositories[%d]: projectKey is required", i)
			}
			if strings.TrimSpace(repo.RepositorySlug) == "" {
				return nil, fmt.Errorf("repositories[%d]: repositorySlug is required", i)
			}
		}
		return parsed.Repositories, nil
	}

	if strings.TrimSpace(repositorySlug) == "" {
		return nil, fmt.Errorf("please specify --repositorySlug or --input")
	}

	var repos []models.ExtendedRepository
	for _, item := range strings.Split(repositorySlug, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "/", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return nil, fmt.Errorf("invalid repository identifier format: %s", item)
		}
		repos = append(repos, models.ExtendedRepository{
			ProjectKey:     strings.TrimSpace(parts[0]),
			RepositorySlug: strings.TrimSpace(parts[1]),
		})
	}
	if len(repos) == 0 {
		return nil, fmt.Errorf("no repositories specified")
	}
	return repos, nil
}
