package utils

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinisman/bbctl/internal/config"
	"github.com/vinisman/bbctl/internal/models"
	openapi "github.com/vinisman/bitbucket-sdk-go/openapi"
)

func testWh(id *int32, name string) openapi.RestWebhook {
	return openapi.RestWebhook{Id: id, Name: &name}
}

func testWhID(v int32) *int32 { return &v }

func testWebhookOps() RepoItemOps[openapi.RestWebhook, int32] {
	return RepoItemOps[openapi.RestWebhook, int32]{
		GetItems: func(r models.ExtendedRepository) []openapi.RestWebhook {
			if r.Webhooks == nil {
				return nil
			}
			return *r.Webhooks
		},
		SetItems: func(r *models.ExtendedRepository, items []openapi.RestWebhook) { r.Webhooks = &items },
		GetID: func(it openapi.RestWebhook) (int32, bool) {
			if it.Id == nil {
				return 0, false
			}
			return *it.Id, true
		},
		Equal: func(a, b openapi.RestWebhook) bool {
			return SafeValue(a.Name) == SafeValue(b.Name)
		},
	}
}

func TestDiffRepoItemsDeterministicOrder(t *testing.T) {
	src := models.ExtendedRepository{
		ProjectKey:     "DEMO",
		RepositorySlug: "app",
		Webhooks:       &[]openapi.RestWebhook{testWh(testWhID(3), "c"), testWh(testWhID(1), "a"), testWh(testWhID(2), "b")},
	}
	tgt := models.ExtendedRepository{
		ProjectKey:     "DEMO",
		RepositorySlug: "app",
		Webhooks: &[]openapi.RestWebhook{
			testWh(testWhID(2), "b2"),
			testWh(testWhID(1), "a2"),
			testWh(nil, "n1"),
			testWh(nil, "n2"),
		},
	}
	ops := testWebhookOps()

	for i := 0; i < 20; i++ {
		create, update, del := DiffRepoItems(src, tgt, ops)
		if len(del) != 1 || *del[0].Id != 3 {
			t.Fatalf("unexpected delete order: %+v", del)
		}
		if len(update) != 2 || *update[0].Id != 2 || *update[1].Id != 1 {
			t.Fatalf("unexpected update order: %+v", update)
		}
		if len(create) != 2 || SafeValue(create[0].Name) != "n1" || SafeValue(create[1].Name) != "n2" {
			t.Fatalf("unexpected create order: %+v", create)
		}
	}
}

func TestParseFileWarnUnknownDoesNotFail(t *testing.T) {
	prevLogger := config.GlobalLogger
	config.GlobalLogger = slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() { config.GlobalLogger = prevLogger })

	path := filepath.Join(t.TempDir(), "unknown.yaml")
	content := "repositories:\n  - projectKey: DEMO\n    repositorySlug: app\n    typoField: true\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	var parsed models.RepositoryYaml
	parseErr := ParseFileWarnUnknown(path, &parsed)
	_ = w.Close()
	os.Stderr = old
	out, _ := io.ReadAll(r)
	_ = r.Close()

	if parseErr != nil {
		t.Fatalf("unexpected parse error: %v", parseErr)
	}
	if len(parsed.Repositories) != 1 || parsed.Repositories[0].ProjectKey != "DEMO" {
		t.Fatalf("unexpected parsed data: %+v", parsed)
	}
	if !strings.Contains(string(out), "warning:") {
		t.Fatalf("expected warning on stderr, got %q", string(out))
	}
}
