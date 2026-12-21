package defaultreviewer

import (
	"github.com/spf13/cobra"
)

// RepoDefaultReviewerCmd returns the parent command for repository default reviewers.
func RepoDefaultReviewerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "default-reviewer",
		Short: "Manage default reviewers for repositories",
		Long:  "Manage default reviewer conditions for pull requests in Bitbucket repositories.",
	}

	cmd.AddCommand(
		GetDefaultReviewerCmd(),
		CreateDefaultReviewerCmd(),
		UpdateDefaultReviewerCmd(),
		DeleteDefaultReviewerCmd(),
		DiffDefaultReviewerCmd(),
	)

	return cmd
}
