package defaultreviewer

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vinisman/bbctl/internal/bitbucket"
	"github.com/vinisman/bbctl/internal/models"
	"github.com/vinisman/bbctl/utils"
)

// DiffDefaultReviewerCmd returns a command to compare and apply project default reviewer conditions.
func DiffDefaultReviewerCmd() *cobra.Command {
	var (
		source           string
		target           string
		output           string
		apply            bool
		forceUpdate      bool
		applyResultOut   string
		applyRollbackOut string
		rollbackFile     string
		quiet            bool
		allowEmptyTarget bool
	)

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Compare default reviewers between two files and generate/apply diff",
		Long: `Compare project default reviewer conditions between two YAML/JSON files and generate a diff with three sections:
 - create: conditions present in TARGET without id, and conditions with ids that are in TARGET but not in SOURCE
 - update: conditions with the same id present in both files, but with different fields
 - delete: conditions with ids present in SOURCE but not in TARGET

Notes:
 - Matching is done by projectKey for projects, and by numeric id for conditions when id is present.
 - Reviewers and reviewer groups are compared as unordered sets, so changing only their order does not produce an update.
 - Conditions in TARGET without id are ALWAYS treated as creations and do not prevent deletions of SOURCE conditions.

Options:
 - --apply: execute the diff against Bitbucket (delete, then update, then create)
 - --force-update: force update section to include ALL target conditions whose id exists in source (even if they are identical)
 - --apply-result-out: after --apply, FILE path to save created+updated projects; format depends on -o (json/yaml)
 - --apply-rollback-out: save a rollback plan file after successful --apply
 - --rollback: execute a rollback plan file (reverses a previous apply)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if output != "yaml" && output != "json" {
				return fmt.Errorf("invalid output format: %s, allowed values: yaml, json", output)
			}

			if rollbackFile != "" {
				if apply {
					return fmt.Errorf("--rollback cannot be combined with --apply")
				}
				if source != "" || target != "" || forceUpdate || applyResultOut != "" || applyRollbackOut != "" {
					utils.Warnf("--rollback ignores --source/--target/--force-update/--apply-result-out/--apply-rollback-out")
				}
				plan, err := utils.ReadProjectRollbackPlan(rollbackFile)
				if err != nil {
					return fmt.Errorf("failed to read rollback file: %w", err)
				}
				client, err := bitbucket.NewClient(context.Background())
				if err != nil {
					return err
				}
				if len(plan.Delete) > 0 {
					if err := client.DeleteProjectDefaultReviewers(plan.Delete); err != nil {
						return fmt.Errorf("rollback delete failed: %w", err)
					}
				}
				if len(plan.Update) > 0 {
					if _, err := client.UpdateProjectDefaultReviewers(plan.Update); err != nil {
						return fmt.Errorf("rollback update failed: %w", err)
					}
				}
				if len(plan.Create) > 0 {
					if _, err := client.CreateProjectDefaultReviewers(plan.Create); err != nil {
						return fmt.Errorf("rollback create failed: %w", err)
					}
				}
				if quiet {
					return nil
				}
				return utils.PrintStructured("rollback", plan, output, "")
			}

			if source == "" || target == "" {
				return fmt.Errorf("both --source and --target are required")
			}
			if applyResultOut != "" && !apply {
				return fmt.Errorf("--apply-result-out can only be used together with --apply")
			}
			if applyRollbackOut != "" && !apply {
				return fmt.Errorf("--apply-rollback-out can only be used together with --apply")
			}

			var parsedSource models.ProjectDefaultReviewerYaml
			if err := utils.ParseFileWarnUnknown(source, &parsedSource); err != nil {
				return fmt.Errorf("failed to parse source file: %w", err)
			}
			var parsedTarget models.ProjectDefaultReviewerYaml
			if err := utils.ParseFileWarnUnknown(target, &parsedTarget); err != nil {
				return fmt.Errorf("failed to parse target file: %w", err)
			}

			diff, err := generateProjectDefaultReviewerDiff(parsedSource.Projects, parsedTarget.Projects)
			if err != nil {
				return fmt.Errorf("failed to generate diff: %w", err)
			}

			if forceUpdate {
				diff.Update = utils.ForceUpdateProjectBySourceIDs(parsedSource.Projects, parsedTarget.Projects, projectDefaultReviewerOps())
			}

			if apply {
				if len(diff.Delete) > 0 && len(parsedTarget.Projects) == 0 && !allowEmptyTarget {
					return fmt.Errorf("target file has no projects while source would delete existing default reviewer conditions; pass --allow-empty-target to confirm")
				}
				client, err := bitbucket.NewClient(context.Background())
				if err != nil {
					return err
				}

				if err := client.ValidateProjectDefaultReviewerConditions(diff.Create, false); err != nil {
					return fmt.Errorf("preflight validation failed: %w", err)
				}
				if err := client.ValidateProjectDefaultReviewerConditions(diff.Update, true); err != nil {
					return fmt.Errorf("preflight validation failed: %w", err)
				}

				writeRollback := func(updated, created []models.ProjectDefaultReviewers) error {
					if applyRollbackOut == "" {
						return nil
					}
					rollbackPlan := utils.BuildProjectRollbackPlan(parsedSource.Projects, *diff, updated, created, projectDefaultReviewerOps())
					if err := utils.WriteProjectRollbackPlan(applyRollbackOut, output, rollbackPlan); err != nil {
						return fmt.Errorf("failed to write rollback plan: %w", err)
					}
					return nil
				}
				applyFailure := func(stageErr error, updated, created []models.ProjectDefaultReviewers) error {
					if rbErr := writeRollback(updated, created); rbErr != nil {
						return fmt.Errorf("%w (also %v)", stageErr, rbErr)
					}
					return stageErr
				}

				if len(diff.Delete) > 0 {
					if err := client.DeleteProjectDefaultReviewers(diff.Delete); err != nil {
						return applyFailure(fmt.Errorf("apply delete failed: %w", err), nil, nil)
					}
				}

				var updatedProjects []models.ProjectDefaultReviewers
				if len(diff.Update) > 0 {
					updatedProjects, err = client.UpdateProjectDefaultReviewers(diff.Update)
					if err != nil {
						return applyFailure(fmt.Errorf("apply update failed: %w", err), updatedProjects, nil)
					}
				}

				var createdProjects []models.ProjectDefaultReviewers
				if len(diff.Create) > 0 {
					createdProjects, err = client.CreateProjectDefaultReviewers(diff.Create)
					if err != nil {
						return applyFailure(fmt.Errorf("apply create failed: %w", err), updatedProjects, createdProjects)
					}
				}

				if err := writeRollback(updatedProjects, createdProjects); err != nil {
					return err
				}

				projectsOut := append([]models.ProjectDefaultReviewers{}, updatedProjects...)
				projectsOut = append(projectsOut, createdProjects...)
				if applyResultOut != "" {
					if err := utils.WriteProjectsToFile(applyResultOut, projectsOut, output); err != nil {
						return fmt.Errorf("failed to write apply result to file: %w", err)
					}
				}
				applyResult := map[string]interface{}{
					"updated": updatedProjects,
					"created": createdProjects,
					"deleted": diff.Delete,
				}
				return utils.PrintStructured("apply", applyResult, output, "")
			}

			return utils.PrintStructured("diff", diff, output, "")
		},
	}

	cmd.Flags().StringVarP(&source, "source", "s", "", "Source YAML or JSON file (current state)")
	cmd.Flags().StringVarP(&target, "target", "t", "", "Target YAML or JSON file (desired state)")
	cmd.Flags().StringVarP(&output, "output", "o", "json", "Output format: yaml or json")
	cmd.Flags().BoolVarP(&apply, "apply", "a", false, "Apply the diff to Bitbucket: delete, then update, then create")
	cmd.Flags().BoolVar(&forceUpdate, "force-update", false, "Force update section to include ALL target conditions whose id exists in source")
	cmd.Flags().StringVar(&applyResultOut, "apply-result-out", "", "After --apply: FILE path to save created+updated projects; format controlled by -o (json/yaml)")
	cmd.Flags().StringVar(&applyRollbackOut, "apply-rollback-out", "", "Write rollback plan to file after successful --apply (json or yaml)")
	cmd.Flags().StringVar(&rollbackFile, "rollback", "", "Execute rollback plan from file (reverses a previous apply)")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "Suppress printing rollback plan to stdout during --rollback")
	cmd.Flags().BoolVar(&allowEmptyTarget, "allow-empty-target", false, "Allow --apply when target file has no projects (confirms deleting all source conditions)")

	return cmd
}

// ProjectDefaultReviewerDiff represents the diff result.
type ProjectDefaultReviewerDiff = models.ProjectDiff

func projectDefaultReviewerOps() utils.ProjectItemOps[models.DefaultReviewerCondition, int32] {
	return utils.ProjectItemOps[models.DefaultReviewerCondition, int32]{
		GetItems: func(p models.ProjectDefaultReviewers) []models.DefaultReviewerCondition {
			return p.DefaultReviewers
		},
		SetItems: func(p *models.ProjectDefaultReviewers, items []models.DefaultReviewerCondition) {
			p.DefaultReviewers = items
		},
		GetID: func(it models.DefaultReviewerCondition) (int32, bool) {
			if it.Id <= 0 {
				return 0, false
			}
			return it.Id, true
		},
		Equal: bitbucket.AreDefaultReviewerConditionsEqual,
	}
}

// generateProjectDefaultReviewerDiff compares source and target project default reviewer conditions.
func generateProjectDefaultReviewerDiff(src, tgt []models.ProjectDefaultReviewers) (*ProjectDefaultReviewerDiff, error) {
	return utils.GenerateProjectDiff(src, tgt, projectDefaultReviewerOps())
}
