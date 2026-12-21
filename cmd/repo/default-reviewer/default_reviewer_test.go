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

func TestRepoDefaultReviewerCommandTree(t *testing.T) {
	cmd := RepoDefaultReviewerCmd()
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

func TestRepoDefaultReviewerCommandFlags(t *testing.T) {
	tests := []struct {
		name  string
		cmd   *cobra.Command
		flags []string
	}{
		{"get", GetDefaultReviewerCmd(), []string{"repositorySlug", "output", "input"}},
		{"create", CreateDefaultReviewerCmd(), []string{"input", "output"}},
		{"update", UpdateDefaultReviewerCmd(), []string{"input", "output"}},
		{"delete", DeleteDefaultReviewerCmd(), []string{"input", "projectKey", "repositorySlug", "ids"}},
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

func TestRepoDefaultReviewerValidation(t *testing.T) {
	withTestConfig(t)

	emptyRepos := writeTempFile(t, "empty.yaml", "repositories: []\n")
	repoWithoutConditions := writeTempFile(t, "no-conditions.yaml", "repositories:\n  - projectKey: DEMO\n    repositorySlug: app\n")
	repoWhitespaceKey := writeTempFile(t, "whitespace-key.yaml", "repositories:\n  - projectKey: \"   \"\n    repositorySlug: app\n    defaultReviewers:\n      - requiredApprovals: 1\n        sourceMatcher:\n          id: main\n          type:\n            id: BRANCH\n        targetMatcher:\n          id: main\n          type:\n            id: BRANCH\n")
	repoWhitespaceSlug := writeTempFile(t, "whitespace-slug.yaml", "repositories:\n  - projectKey: DEMO\n    repositorySlug: \"   \"\n    defaultReviewers:\n      - requiredApprovals: 1\n        sourceMatcher:\n          id: main\n          type:\n            id: BRANCH\n        targetMatcher:\n          id: main\n          type:\n            id: BRANCH\n")
	conditionMissingTarget := writeTempFile(t, "missing-target.yaml", `repositories:
  - projectKey: DEMO
    repositorySlug: app
    defaultReviewers:
      - requiredApprovals: 1
        sourceMatcher:
          id: "refs/heads/main"
          type:
            id: "BRANCH"
`)
	updateWithoutID := writeTempFile(t, "update-no-id.yaml", `repositories:
  - projectKey: DEMO
    repositorySlug: app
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
	deleteWithoutID := writeTempFile(t, "delete-no-id.yaml", `repositories:
  - projectKey: DEMO
    repositorySlug: app
    defaultReviewers:
      - requiredApprovals: 1
`)
	deleteEmptyConditions := writeTempFile(t, "delete-empty.yaml", `repositories:
  - projectKey: DEMO
    repositorySlug: app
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
		{"create empty file", CreateDefaultReviewerCmd(), []string{"--input", emptyRepos}, "no repositories found in file"},
		{"create whitespace projectKey", CreateDefaultReviewerCmd(), []string{"--input", repoWhitespaceKey}, "projectKey is required"},
		{"create whitespace repositorySlug", CreateDefaultReviewerCmd(), []string{"--input", repoWhitespaceSlug}, "repositorySlug is required"},
		{"create without conditions", CreateDefaultReviewerCmd(), []string{"--input", repoWithoutConditions}, "no default reviewers defined in file"},
		{"create invalid condition", CreateDefaultReviewerCmd(), []string{"--input", conditionMissingTarget}, "targetMatcher is required"},
		{"update without id", UpdateDefaultReviewerCmd(), []string{"--input", updateWithoutID}, "id is required"},
		{"delete without args", DeleteDefaultReviewerCmd(), nil, "either --input or --repositorySlug and --ids must be provided"},
		{"delete input and flags", DeleteDefaultReviewerCmd(), []string{"--input", emptyRepos, "--repositorySlug", "DEMO/app", "--ids", "1"}, "--input cannot be used together"},
		{"delete invalid id", DeleteDefaultReviewerCmd(), []string{"--repositorySlug", "DEMO/app", "--ids", "abc"}, "invalid default reviewer condition id"},
		{"delete non-positive id", DeleteDefaultReviewerCmd(), []string{"--repositorySlug", "DEMO/app", "--ids", "0"}, "invalid default reviewer condition id"},
		{"delete invalid identifier", DeleteDefaultReviewerCmd(), []string{"--repositorySlug", "DEMO", "--ids", "1"}, "invalid repository identifier format"},
		{"delete empty input file", DeleteDefaultReviewerCmd(), []string{"--input", emptyRepos}, "no repositories found in file"},
		{"delete condition without id", DeleteDefaultReviewerCmd(), []string{"--input", deleteWithoutID}, "id is required"},
		{"delete no conditions", DeleteDefaultReviewerCmd(), []string{"--input", deleteEmptyConditions}, "no default reviewers defined for deletion"},
		{"get without args", GetDefaultReviewerCmd(), nil, "please specify --repositorySlug or --input"},
		{"get invalid identifier", GetDefaultReviewerCmd(), []string{"--repositorySlug", "DEMO"}, "invalid repository identifier format"},
		{"get input and flags", GetDefaultReviewerCmd(), []string{"--input", emptyRepos, "--repositorySlug", "DEMO/app"}, "--input cannot be used together"},
		{"get empty input file", GetDefaultReviewerCmd(), []string{"--input", emptyRepos}, "no repositories found in file"},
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
