package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

type migrateEnvelope struct {
	OK   bool `json:"ok"`
	Data struct {
		UpToDate        bool  `json:"up_to_date"`
		Migrated        int   `json:"migrated"`
		NetworkPending  bool  `json:"network_pending"`
		LoomUnpublished *bool `json:"loom_unpublished"`
		Files           []struct {
			Kind string `json:"kind"`
			Path string `json:"path"`
		} `json:"files"`
	} `json:"data"`
	Warnings []struct {
		Code    string            `json:"code"`
		Params  map[string]string `json:"params"`
		Message string            `json:"message"`
	} `json:"warnings"`
}

func TestMigrateUpToDateRemembersUnpublishedLoom(t *testing.T) {
	skipShort(t)
	project := buildHistoricalProject(t, "1.7.0")
	t.Chdir(project.root)
	if stdout, stderr, code := project.run("project", ":migrate"); code != 0 || stderr != "" {
		t.Fatalf("first project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	upToDate := "[ok] " + i18n.T("en", "cli.project.migrate.up_to_date", nil)
	pushLine := i18n.T("en", "cli.project.migrate.push", nil)
	wantPublished := upToDate + "\n" + pushLine + "\n"

	stdout, stderr, code := project.run("project", ":migrate")
	if code != 0 || stderr != "" || stdout != wantPublished {
		t.Fatalf("up-to-date migrate = %q/%q/%d, want %q//0", stdout, stderr, code, wantPublished)
	}
	stdout, stderr, code = project.run("project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" || stdout != wantPublished {
		t.Fatalf("up-to-date dry-run = %q/%q/%d, want %q//0", stdout, stderr, code, wantPublished)
	}
	stdout, stderr, code = project.run("--json", "project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("--json up-to-date migrate = %q/%q/%d", stdout, stderr, code)
	}
	var envelope migrateEnvelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || !envelope.Data.UpToDate || envelope.Data.LoomUnpublished == nil || !*envelope.Data.LoomUnpublished {
		t.Errorf("envelope = %+v, want up_to_date and loom_unpublished true", envelope)
	}
	if len(envelope.Warnings) != 0 {
		t.Errorf("warnings = %+v, want none", envelope.Warnings)
	}

	if stdout, stderr, code := project.run("loom", ":push"); code != 0 || stderr != "" {
		t.Fatalf("loom :push = %q/%q/%d", stdout, stderr, code)
	}
	wantClean := upToDate + "\n"
	stdout, stderr, code = project.run("project", ":migrate")
	if code != 0 || stderr != "" || stdout != wantClean {
		t.Fatalf("migrate after loom :push = %q/%q/%d, want %q//0", stdout, stderr, code, wantClean)
	}
	stdout, stderr, code = project.run("--json", "project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("--json migrate after loom :push = %q/%q/%d", stdout, stderr, code)
	}
	envelope = migrateEnvelope{}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || !envelope.Data.UpToDate || envelope.Data.LoomUnpublished == nil || *envelope.Data.LoomUnpublished {
		t.Errorf("envelope = %+v, want up_to_date and loom_unpublished false", envelope)
	}
	if !strings.Contains(stdout, `"loom_unpublished":false`) {
		t.Errorf("json lacks loom_unpublished false: %s", stdout)
	}
}

func TestMigrateUpToDatePushWarningsTextAndJSON(t *testing.T) {
	skipShort(t)
	project := buildHistoricalProject(t, "1.0.0")
	t.Chdir(project.root)
	originURL := runGit(t, project.r, project.clone, "remote", "get-url", "origin")
	missing := fileURLOf(filepath.Join(t.TempDir(), "missing.git"))
	runGit(t, project.r, project.clone, "remote", "set-url", "--push", "origin", missing)

	stdout, stderr, code := project.run("--json", "project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("first --json migrate = %q/%q/%d", stdout, stderr, code)
	}
	var envelope migrateEnvelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK {
		t.Fatalf("first migrate failed: %s", stdout)
	}
	foundFailed := false
	for _, warning := range envelope.Warnings {
		if warning.Code == "W_PUSH_FAILED" && warning.Params["repo"] == "api" {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Fatalf("first migrate warnings = %+v, want W_PUSH_FAILED for api", envelope.Warnings)
	}

	// Still failing: the up-to-date run warns in text and keeps exit 0.
	stdout, stderr, code = project.run("project", ":migrate")
	if code != 0 || !strings.Contains(stdout, i18n.T("en", "cli.project.migrate.up_to_date", nil)) {
		t.Fatalf("up-to-date text migrate = %q/%q/%d", stdout, stderr, code)
	}
	wantFailed := warnLine(i18n.T("en", "warn.push_failed", map[string]string{"repo": "api"}))
	if stderr != wantFailed {
		t.Errorf("stderr = %q, want %q", stderr, wantFailed)
	}

	stdout, stderr, code = project.run("--json", "project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("up-to-date --json migrate = %q/%q/%d", stdout, stderr, code)
	}
	envelope = migrateEnvelope{}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || !envelope.Data.UpToDate {
		t.Errorf("envelope = %+v, want ok and up_to_date", envelope)
	}
	foundFailed = false
	for _, warning := range envelope.Warnings {
		if warning.Code == "W_PUSH_FAILED" && warning.Params["repo"] == "api" && warning.Message != "" {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Errorf("up-to-date warnings = %+v, want W_PUSH_FAILED for api", envelope.Warnings)
	}

	// Fixing the push URL and adding a foreign commit gives W_PUSH_SKIPPED.
	runGit(t, project.r, project.clone, "remote", "set-url", "--push", "origin", originURL)
	writeRepoFile(t, project.clone, "user.txt", "user\n")
	runGit(t, project.r, project.clone, "add", "--", "user.txt")
	runGit(t, project.r, project.clone, "commit", "-m", "user: work")
	remoteBefore := runGit(t, project.r, project.clone, "ls-remote", "origin", "refs/heads/main")

	stdout, stderr, code = project.run("project", ":migrate")
	if code != 0 || !strings.Contains(stdout, i18n.T("en", "cli.project.migrate.up_to_date", nil)) {
		t.Fatalf("foreign text migrate = %q/%q/%d", stdout, stderr, code)
	}
	wantSkipped := warnLine(i18n.T("en", "warn.push_skipped_repo", map[string]string{
		"repo":   "api",
		"reason": i18n.T("en", "warn.push.reason.foreign_commits", nil),
	}))
	if stderr != wantSkipped {
		t.Errorf("stderr = %q, want %q", stderr, wantSkipped)
	}
	if got := runGit(t, project.r, project.clone, "ls-remote", "origin", "refs/heads/main"); got != remoteBefore {
		t.Errorf("remote head changed: %s -> %s", remoteBefore, got)
	}

	stdout, stderr, code = project.run("--json", "project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("foreign --json migrate = %q/%q/%d", stdout, stderr, code)
	}
	envelope = migrateEnvelope{}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	foundSkipped := false
	for _, warning := range envelope.Warnings {
		if warning.Code == "W_PUSH_SKIPPED" && warning.Params["repo"] == "api" &&
			warning.Params["reason"] == "foreign-commits" && warning.Message != "" {
			foundSkipped = true
		}
	}
	if !foundSkipped {
		t.Errorf("warnings = %+v, want W_PUSH_SKIPPED foreign-commits for api", envelope.Warnings)
	}
}

func TestConfigOnlyPendingSkipsDirtyLoomAndNetworkPending(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	t.Chdir(root)
	if _, _, code := run("loom", ":push"); code != 0 {
		t.Fatalf("baseline loom :push exit %d", code)
	}
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := config.Path(cfgDir)
	if err := os.WriteFile(configPath, []byte(`{"format":1,"lang":"en"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyPath := filepath.Join(root, "loom", "documents", "dirty.md")
	writeCLIFile(t, filepath.Join(root, "loom"), "documents/dirty.md", "dirty\n")
	loomHead := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD")

	stdout, stderr, code := run("--json", "project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("dry-run = %q/%q/%d", stdout, stderr, code)
	}
	var envelope migrateEnvelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || envelope.Data.UpToDate || envelope.Data.Migrated != 1 || envelope.Data.NetworkPending ||
		len(envelope.Data.Files) != 1 || envelope.Data.Files[0].Kind != "config" {
		t.Errorf("dry-run envelope = %+v, want one config file and no network pending", envelope)
	}
	if got := formatOfFile(t, configPath); got != formatid.Legacy(1) {
		t.Errorf("config format after dry-run = %s, want -1", got.String())
	}
	if stdout, stderr, code := run("project", ":migrate"); code != 0 || stderr != "" {
		t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	if got := formatOfFile(t, configPath); got != cherenkov1 {
		t.Errorf("config format = %s, want cherenkov-1", got.String())
	}
	if _, err := os.Stat(dirtyPath); err != nil {
		t.Errorf("dirty loom file was touched: %v", err)
	}
	if got := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD"); got != loomHead {
		t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
	}
}
