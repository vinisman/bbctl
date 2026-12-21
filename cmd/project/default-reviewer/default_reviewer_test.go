package defaultreviewer

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/vinisman/bbctl/internal/config"
)

func withTestConfig(t *testing.T) {
	t.Helper()
	prevCfg, prevLogger := config.GlobalCfg, config.GlobalLogger
	config.GlobalCfg = &config.Config{BaseURL: "http://127.0.0.1:1", Token: "test-token"}
	config.GlobalLogger = slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() {
		config.GlobalCfg, config.GlobalLogger = prevCfg, prevLogger
	})
}

func runCmd(t *testing.T, cmd *cobra.Command, args ...string) error {
	t.Helper()
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	return cmd.Execute()
}

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProjectDefaultReviewerCommandTree(t *testing.T) {
	cmd := ProjectDefaultReviewerCmd()
	if cmd.Use != "default-reviewer" {
		t.Fatalf("Use = %q", cmd.Use)
	}
	want := []string{"get", "create", "update", "delete"}
	got := map[string]bool{}
	for _, sub := range cmd.Commands() {
		got[sub.Name()] = true
	}
	for _, name := range want {
		if !got[name] {
			t.Fatalf("missing subcommand %q", name)
		}
	}
}

func TestProjectDefaultReviewerCommandFlags(t *testing.T) {
	tests := []struct {
		name  string
		cmd   *cobra.Command
		flags []string
	}{
		{"get", GetDefaultReviewerCmd(), []string{"projectKey", "output", "input"}},
		{"create", CreateDefaultReviewerCmd(), []string{"input", "output"}},
		{"update", UpdateDefaultReviewerCmd(), []string{"input", "output"}},
		{"delete", DeleteDefaultReviewerCmd(), []string{"input", "projectKey", "ids"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, flag := range tt.flags {
				if tt.cmd.Flags().Lookup(flag) == nil {
					t.Fatalf("missing flag %q", flag)
				}
			}
		})
	}
}

func TestProjectDefaultReviewerValidation(t *testing.T) {
	withTestConfig(t)

	emptyProjects := writeTempFile(t, "empty.yaml", "projects: []\n")
	projectWithoutConditions := writeTempFile(t, "no-conditions.yaml", "projects:\n  - projectKey: DEMO\n")
	projectWithoutKey := writeTempFile(t, "no-key.yaml", `projects:
  - defaultReviewers:
      - requiredApprovals: 1
        sourceMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
        targetMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
`)
	projectWhitespaceKey := writeTempFile(t, "whitespace-key.yaml", `projects:
  - projectKey: "   "
    defaultReviewers:
      - requiredApprovals: 1
        sourceMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
        targetMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
`)
	conditionMissingTarget := writeTempFile(t, "missing-target.yaml", `projects:
  - projectKey: DEMO
    defaultReviewers:
      - requiredApprovals: 1
        sourceMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
`)
	updateWithoutID := writeTempFile(t, "update-no-id.yaml", `projects:
  - projectKey: DEMO
    defaultReviewers:
      - requiredApprovals: 1
        sourceMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
        targetMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
`)
	deleteWithoutID := writeTempFile(t, "delete-no-id.yaml", `projects:
  - projectKey: DEMO
    defaultReviewers:
      - requiredApprovals: 1
`)
	deleteEmptyConditions := writeTempFile(t, "delete-empty.yaml", `projects:
  - projectKey: DEMO
    defaultReviewers: []
`)
	missingFile := filepath.Join(t.TempDir(), "missing.yaml")

	tests := []struct {
		name    string
		cmd     *cobra.Command
		args    []string
		wantErr string
	}{
		{"create without input", CreateDefaultReviewerCmd(), nil, "--input is required"},
		{"update without input", UpdateDefaultReviewerCmd(), nil, "--input is required"},
		{"create invalid output", CreateDefaultReviewerCmd(), []string{"--input", missingFile, "--output", "xml"}, "invalid output format"},
		{"update invalid output", UpdateDefaultReviewerCmd(), []string{"--input", missingFile, "--output", "xml"}, "invalid output format"},
		{"create missing file", CreateDefaultReviewerCmd(), []string{"--input", missingFile}, "failed to parse input file"},
		{"create empty file", CreateDefaultReviewerCmd(), []string{"--input", emptyProjects}, "no projects found in file"},
		{"create without conditions", CreateDefaultReviewerCmd(), []string{"--input", projectWithoutConditions}, "no default reviewers defined in file"},
		{"create without project key", CreateDefaultReviewerCmd(), []string{"--input", projectWithoutKey}, "projectKey is required"},
		{"create whitespace project key", CreateDefaultReviewerCmd(), []string{"--input", projectWhitespaceKey}, "projectKey is required"},
		{"create invalid condition", CreateDefaultReviewerCmd(), []string{"--input", conditionMissingTarget}, "targetMatcher is required"},
		{"update without id", UpdateDefaultReviewerCmd(), []string{"--input", updateWithoutID}, "id is required"},
		{"delete without args", DeleteDefaultReviewerCmd(), nil, "either --input or --projectKey and --ids must be provided"},
		{"delete input and flags", DeleteDefaultReviewerCmd(), []string{"--input", emptyProjects, "--projectKey", "DEMO", "--ids", "1"}, "--input cannot be used together"},
		{"delete invalid id", DeleteDefaultReviewerCmd(), []string{"--projectKey", "DEMO", "--ids", "abc"}, "invalid default reviewer condition id"},
		{"delete non-positive id", DeleteDefaultReviewerCmd(), []string{"--projectKey", "DEMO", "--ids", "0"}, "invalid default reviewer condition id"},
		{"delete empty input file", DeleteDefaultReviewerCmd(), []string{"--input", emptyProjects}, "no projects found in file"},
		{"delete condition without id", DeleteDefaultReviewerCmd(), []string{"--input", deleteWithoutID}, "id is required"},
		{"delete no conditions", DeleteDefaultReviewerCmd(), []string{"--input", deleteEmptyConditions}, "no default reviewers defined for deletion"},
		{"get without args", GetDefaultReviewerCmd(), nil, "please specify --projectKey or --input"},
		{"get input and flags", GetDefaultReviewerCmd(), []string{"--input", emptyProjects, "--projectKey", "DEMO"}, "--input cannot be used together"},
		{"get empty input file", GetDefaultReviewerCmd(), []string{"--input", emptyProjects}, "no projects found in file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runCmd(t, tt.cmd, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got error %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
