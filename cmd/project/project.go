package project

import (
	"github.com/spf13/cobra"
	defaultreviewer "github.com/vinisman/bbctl/cmd/project/default-reviewer"
	"github.com/vinisman/bbctl/cmd/project/permission"
)

func NewProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage Bitbucket projects",
	}

	cmd.AddCommand(
		NewGetCmd(),
		NewCreateCmd(),
		NewUpdateCmd(),
		NewDeleteCmd(),

		// permissions
		permission.ProjectPermissionCmd(),

		// default-reviewers
		defaultreviewer.ProjectDefaultReviewerCmd(),
	)

	return cmd
}
