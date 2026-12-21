package defaultreviewer

import (
	"github.com/spf13/cobra"
)

// ProjectDefaultReviewerCmd returns the parent command for project default reviewers.
func ProjectDefaultReviewerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "default-reviewer",
		Short: "Manage default reviewers for projects",
		Long:  "Manage default reviewer conditions for pull requests at the Bitbucket project level.",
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
