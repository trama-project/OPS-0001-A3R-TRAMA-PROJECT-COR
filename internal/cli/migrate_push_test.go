package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

// downgradeLoomManifest rewrites loom.json to format 1 as an uncommitted change,
// reproducing a 1.2.x loom waiting for project :migrate.
func downgradeLoomManifest(t *testing.T, loom string) {
	t.Helper()
	path := filepath.Join(loom, "loom.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["format"] = 1
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pendingMigrationMessage(root string) string {
	return i18n.T("en", "cli.project.status.migration_pending", map[string]string{
		"path":      filepath.Join(root, "loom", "loom.json"),
		"kind":      "loom",
		"found":     "-1",
		"supported": "cherenkov-1",
	})
}

func TestLoomPushWithPendingMigrationBreaksCycle(t *testing.T) {
	skipShort(t)
	r, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	loom := filepath.Join(root, "loom")
	downgradeLoomManifest(t, loom)

	// loom :push no longer refuses pending migrations: it commits and pushes and
	// leaves the loom clean so project :migrate can run.
	stdout, stderr, code := run("loom", ":push")
	if code != 0 {
		t.Fatalf("loom :push = %q/%q/%d, want success with a warning", stdout, stderr, code)
	}
	wantWarn := warnLine(pendingMigrationMessage(root))
	if !strings.Contains(stderr, wantWarn) {
		t.Errorf("stderr = %q, want the pending migration warning %q", stderr, wantWarn)
	}
	if dirty := runGit(t, r, loom, "status", "--porcelain"); dirty != "" {
		t.Errorf("the loom is dirty after loom :push: %q", dirty)
	}
	if subject := runGit(t, r, loom, "log", "-1", "--format=%s"); subject != "chore(loom): update via trama" {
		t.Errorf("commit subject = %q", subject)
	}

	if stdout, stderr, code := run("project", ":migrate"); code != 0 {
		t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	if got := fileFormatOf(t, filepath.Join(loom, "loom.json")); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Fatalf("loom.json format = %s, want cherenkov-1", got)
	}

	if stdout, stderr, code := run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("loom :push after migrate = %q/%q/%d", stdout, stderr, code)
	}
	if count := runGit(t, r, loom, "rev-list", "--count", "HEAD"); count != "2" {
		t.Errorf("loom commits = %s, want 2 (initial and migration)", count)
	}
	if stdout, stderr, code := run("loom", ":pull"); code != 0 || !strings.Contains(stdout, "up to date") {
		t.Errorf("loom :pull after publish = %q/%q/%d, want up to date", stdout, stderr, code)
	}
}

func TestLoomPushPendingMigrationWarningIsJSON(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	downgradeLoomManifest(t, filepath.Join(root, "loom"))

	stdout, stderr, code := run("--json", "loom", ":push")
	if code != 0 || stderr != "" {
		t.Fatalf("--json loom :push = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK       bool `json:"ok"`
		Warnings []struct {
			Code    string            `json:"code"`
			Params  map[string]string `json:"params"`
			Message string            `json:"message"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK {
		t.Fatalf("envelope = %+v", envelope)
	}
	if len(envelope.Warnings) != 1 {
		t.Fatalf("warnings = %+v, want one pending migration warning", envelope.Warnings)
	}
	warning := envelope.Warnings[0]
	if warning.Code != "W_MIGRATE_PENDING" {
		t.Errorf("warning code = %q, want W_MIGRATE_PENDING", warning.Code)
	}
	if warning.Message != pendingMigrationMessage(root) {
		t.Errorf("warning message = %q, want %q", warning.Message, pendingMigrationMessage(root))
	}
	if warning.Params["path"] != filepath.Join(root, "loom", "loom.json") {
		t.Errorf("warning params = %+v", warning.Params)
	}
}

func TestProjectMigrateStillRefusesDirtyLoom(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	downgradeLoomManifest(t, filepath.Join(root, "loom"))

	stdout, stderr, code := run("project", ":migrate")
	want := errLine(i18n.T("en", "error.loom.dirty", nil))
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("project :migrate on a dirty loom = %q/%q/%d, want /%q/1", stdout, stderr, code, want)
	}
}
