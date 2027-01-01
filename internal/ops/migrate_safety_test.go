package ops_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

type threeRepoFixture struct {
	root   string
	bares  []string
	clones []string
}

var threeRepoNames = []string{"alpha", "beta", "gamma"}

func newThreeRepoProject(t *testing.T, r gitx.Runner) threeRepoFixture {
	t.Helper()
	loomBare := newEmptyBare(t, r)
	root := newLoomProject(t, r, loomBare)
	f := threeRepoFixture{root: root}
	for _, name := range threeRepoNames {
		bare := newBare(t, r, name)
		if _, err := ops.AddRepo(r, ops.AddRepoOptions{
			Root: root, URL: fileURL(bare), URLPolicy: allowFile,
		}); err != nil {
			t.Fatalf("AddRepo %s: %v", name, err)
		}
		f.bares = append(f.bares, bare)
		f.clones = append(f.clones, filepath.Join(root, "repos", name))
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	downgradeFormat(t, filepath.Join(root, ".trama", "state.json"))
	downgradeFormat(t, filepath.Join(root, "loom", "loom.json"))
	downgradeFormat(t, filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"))
	for _, clone := range f.clones {
		downgradeFormat(t, filepath.Join(clone, ".trama-loomref.json"))
		run(t, r, clone, "add", "--", ".trama-loomref.json")
		run(t, r, clone, "commit", "-m", "legacy pointer")
		run(t, r, clone, "push", "origin", "main")
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom after downgrade: %v", err)
	}
	return f
}

func installFailingHook(t *testing.T, clone string) {
	t.Helper()
	hooks := filepath.Join(clone, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(hooks, "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func repoCommitCount(t *testing.T, r gitx.Runner, dir string) int {
	t.Helper()
	var count int
	if _, err := fmtSscan(run(t, r, dir, "rev-list", "--count", "HEAD"), &count); err != nil {
		t.Fatalf("rev-list count: %v", err)
	}
	return count
}

func fmtSscan(text string, out *int) (int, error) {
	text = strings.TrimSpace(text)
	value := 0
	if text == "" {
		return 0, errors.New("empty count")
	}
	for _, ch := range text {
		if ch < '0' || ch > '9' {
			return 0, errors.New("not a number: " + text)
		}
		value = value*10 + int(ch-'0')
	}
	*out = value
	return 1, nil
}

func remotePointerFormat(t *testing.T, r gitx.Runner, bare string) formatid.ID {
	t.Helper()
	data := run(t, r, bare, "show", "main:.trama-loomref.json")
	var doc struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatalf("remote pointer: %v (%q)", err, data)
	}
	return doc.Format
}

func TestMigrateProjectPushFailureKeepsCommitsAndWarnsRepo(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	offline := f.bares[1] + ".offline"
	if err := os.Rename(f.bares[1], offline); err != nil {
		t.Fatal(err)
	}
	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if err := os.Rename(offline, f.bares[1]); err != nil {
		t.Fatal(err)
	}

	if len(result.PushWarnings) != 1 {
		t.Fatalf("push warnings = %+v, want one", result.PushWarnings)
	}
	warning := result.PushWarnings[0]
	if warning.Code != guard.WarningPushFailed || warning.Params["repo"] != "beta" {
		t.Errorf("warning = %+v, want W_PUSH_FAILED for beta", warning)
	}
	for i, clone := range f.clones {
		if got := fileFormat(t, filepath.Join(clone, ".trama-loomref.json")); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
			t.Errorf("%s pointer format = %s, want cherenkov-1", clone, got.String())
		}
		if got := run(t, r, clone, "log", "-1", "--format=%s"); got != guard.SubjectMigrate {
			t.Errorf("%s head subject = %q", clone, got)
		}
		if got := run(t, r, clone, "status", "--porcelain"); got != "" {
			t.Errorf("%s is dirty after push failure: %q", clone, got)
		}
		_ = i
	}
	if got := remotePointerFormat(t, r, f.bares[0]); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Errorf("alpha remote pointer format = %s, want cherenkov-1", got.String())
	}
	if got := remotePointerFormat(t, r, f.bares[1]); got != formatid.Legacy(1) {
		t.Errorf("beta remote pointer format = %s, want -1 (push failed)", got)
	}
	if got := remotePointerFormat(t, r, f.bares[2]); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Errorf("gamma remote pointer format = %s, want cherenkov-1", got.String())
	}
}

func TestMigrateProjectFirstCommitFailureRestoresEverything(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	installFailingHook(t, f.clones[0])
	counts := make([]int, len(f.clones))
	for i, clone := range f.clones {
		counts[i] = repoCommitCount(t, r, clone)
	}
	stateBefore := readFile(t, filepath.Join(f.root, ".trama", "state.json"))
	manifestBefore := readFile(t, filepath.Join(f.root, "loom", "loom.json"))
	knowledgeBefore := readFile(t, filepath.Join(f.root, "loom", "knowledge", "main", "knowledge.json"))

	_, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Code != failure.CodeMigrateFailed {
		t.Fatalf("error = %v, want E_MIGRATE_FAILED", err)
	}
	for i, clone := range f.clones {
		if got := repoCommitCount(t, r, clone); got != counts[i] {
			t.Errorf("%s commits = %d, want %d", clone, got, counts[i])
		}
		if got := fileFormat(t, filepath.Join(clone, ".trama-loomref.json")); got != formatid.Legacy(1) {
			t.Errorf("%s pointer format = %s, want -1", clone, got)
		}
		if got := run(t, r, clone, "status", "--porcelain"); got != "" {
			t.Errorf("%s is dirty after restore: %q", clone, got)
		}
		if got := remotePointerFormat(t, r, f.bares[i]); got != formatid.Legacy(1) {
			t.Errorf("%s remote pointer format = %s, want -1", clone, got)
		}
	}
	if string(readFile(t, filepath.Join(f.root, ".trama", "state.json"))) != string(stateBefore) {
		t.Error("state.json was not restored")
	}
	if string(readFile(t, filepath.Join(f.root, "loom", "loom.json"))) != string(manifestBefore) {
		t.Error("loom.json was not restored")
	}
	if string(readFile(t, filepath.Join(f.root, "loom", "knowledge", "main", "knowledge.json"))) != string(knowledgeBefore) {
		t.Error("knowledge.json was not restored")
	}
}

func TestMigrateProjectLaterCommitFailureKeepsFirstAndRecovers(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	installFailingHook(t, f.clones[1])
	counts := make([]int, len(f.clones))
	for i, clone := range f.clones {
		counts[i] = repoCommitCount(t, r, clone)
	}

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Code != failure.CodeMigrateFailed {
		t.Fatalf("error = %v, want E_MIGRATE_FAILED", err)
	}
	if ferr.Key != "error.migrate.partial" {
		t.Errorf("key = %q, want error.migrate.partial", ferr.Key)
	}
	if !strings.Contains(ferr.Params["confirmed"], "alpha") {
		t.Errorf("confirmed = %q, want alpha", ferr.Params["confirmed"])
	}
	if !strings.Contains(ferr.Params["pending"], "beta") || !strings.Contains(ferr.Params["pending"], "gamma") {
		t.Errorf("pending = %q, want beta and gamma", ferr.Params["pending"])
	}
	if ferr.Params["backup"] != result.Backup || result.Backup == "" {
		t.Errorf("backup param = %q, result %q", ferr.Params["backup"], result.Backup)
	}

	if got := repoCommitCount(t, r, f.clones[0]); got != counts[0]+1 {
		t.Errorf("alpha commits = %d, want %d", got, counts[0]+1)
	}
	if got := fileFormat(t, filepath.Join(f.clones[0], ".trama-loomref.json")); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Errorf("alpha pointer format = %s, want cherenkov-1", got.String())
	}
	if got := run(t, r, f.clones[0], "status", "--porcelain"); got != "" {
		t.Errorf("alpha is dirty: %q", got)
	}
	for i := 1; i < len(f.clones); i++ {
		if got := repoCommitCount(t, r, f.clones[i]); got != counts[i] {
			t.Errorf("%s commits = %d, want %d", f.clones[i], got, counts[i])
		}
		if got := fileFormat(t, filepath.Join(f.clones[i], ".trama-loomref.json")); got != formatid.Legacy(1) {
			t.Errorf("%s pointer format = %s, want -1", f.clones[i], got)
		}
		if got := run(t, r, f.clones[i], "status", "--porcelain"); got != "" {
			t.Errorf("%s is dirty: %q", f.clones[i], got)
		}
		if got := remotePointerFormat(t, r, f.bares[i]); got != formatid.Legacy(1) {
			t.Errorf("%s remote pointer format = %s, want -1 (nothing published)", f.clones[i], got)
		}
	}
	if got := remotePointerFormat(t, r, f.bares[0]); got != formatid.Legacy(1) {
		t.Errorf("alpha remote pointer format = %s, want -1 (nothing published)", got)
	}
	if got := fileFormat(t, filepath.Join(f.root, "loom", "loom.json")); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Errorf("loom.json format = %s, want cherenkov-1 (migrated files kept)", got.String())
	}

	// The remedy in the error message must finish: publish the migrated loom
	// (loom :push allows pending migrations) and migrate the remaining pointers.
	if err := os.Remove(filepath.Join(f.clones[1], ".git", "hooks", "pre-commit")); err != nil {
		t.Fatal(err)
	}
	if _, err := pushLoom(t, r, f.root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom remedy: %v", err)
	}
	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root}); err != nil {
		t.Fatalf("migrate remedy: %v", err)
	}
	for i := 0; i < len(f.clones); i++ {
		if got := fileFormat(t, filepath.Join(f.clones[i], ".trama-loomref.json")); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
			t.Errorf("%s pointer format after remedy = %s, want cherenkov-1", f.clones[i], got)
		}
		if got := remotePointerFormat(t, r, f.bares[i]); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
			t.Errorf("%s remote pointer format after remedy = %s, want cherenkov-1", f.clones[i], got)
		}
	}
}

func TestMigrateProjectPreflightForeignPointerChangesNothing(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	foreign := `{"format":1,"loom":"https://github.com/other/loom"}`
	pointerPath := filepath.Join(f.clones[1], ".trama-loomref.json")
	if err := os.WriteFile(pointerPath, []byte(foreign), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, r, f.clones[1], "add", "--", ".trama-loomref.json")
	run(t, r, f.clones[1], "commit", "-m", "foreign pointer")

	snapshot := map[string]string{
		filepath.Join(f.root, ".trama", "state.json"):                        string(readFile(t, filepath.Join(f.root, ".trama", "state.json"))),
		filepath.Join(f.root, "loom", "loom.json"):                           string(readFile(t, filepath.Join(f.root, "loom", "loom.json"))),
		filepath.Join(f.root, "loom", "knowledge", "main", "knowledge.json"): string(readFile(t, filepath.Join(f.root, "loom", "knowledge", "main", "knowledge.json"))),
	}
	for _, clone := range f.clones {
		path := filepath.Join(clone, ".trama-loomref.json")
		snapshot[path] = string(readFile(t, path))
	}
	counts := make([]int, len(f.clones))
	for i, clone := range f.clones {
		counts[i] = repoCommitCount(t, r, clone)
	}

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if !failure.Is(err, failure.CodePointerForeign) {
		t.Fatalf("error = %v, want E_POINTER_FOREIGN", err)
	}
	if result.Backup != "" {
		t.Errorf("preflight created a backup: %q", result.Backup)
	}
	if _, statErr := os.Stat(filepath.Join(f.root, ".trama", "backup")); !os.IsNotExist(statErr) {
		entries, _ := os.ReadDir(filepath.Join(f.root, ".trama", "backup"))
		if len(entries) != 0 {
			t.Errorf("preflight created backup entries: %v", entries)
		}
	}
	for path, want := range snapshot {
		if got := string(readFile(t, path)); got != want {
			t.Errorf("%s changed during failed preflight", path)
		}
	}
	for i, clone := range f.clones {
		if got := repoCommitCount(t, r, clone); got != counts[i] {
			t.Errorf("%s commits = %d, want %d", clone, got, counts[i])
		}
		if got := run(t, r, clone, "status", "--porcelain"); got != "" {
			t.Errorf("%s is dirty after failed preflight: %q", clone, got)
		}
	}
}

func TestRerunWarnsSkippedPushForConfirmedRepoWithForeignCommit(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	installFailingHook(t, f.clones[1])
	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root}); !failure.Is(err, failure.CodeMigrateFailed) {
		t.Fatalf("first migrate error = %v, want E_MIGRATE_FAILED", err)
	}
	if err := os.Remove(filepath.Join(f.clones[1], ".git", "hooks", "pre-commit")); err != nil {
		t.Fatal(err)
	}
	// The confirmed repo now also has a foreign commit, so the push lock
	// refuses to publish its migration commit.
	write(t, f.clones[0], "user.txt", "user\n")
	run(t, r, f.clones[0], "add", "--", "user.txt")
	run(t, r, f.clones[0], "commit", "-m", "user: work")
	if _, err := pushLoom(t, r, f.root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom remedy: %v", err)
	}

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err != nil {
		t.Fatalf("migrate remedy: %v", err)
	}
	if len(result.PushWarnings) != 1 {
		t.Fatalf("push warnings = %+v, want one skip for alpha", result.PushWarnings)
	}
	warning := result.PushWarnings[0]
	if warning.Code != guard.WarningPushSkipped || warning.Params["repo"] != "alpha" || warning.Reason != guard.ReasonForeignCommits {
		t.Errorf("warning = %+v, want W_PUSH_SKIPPED foreign-commits for alpha", warning)
	}
	if got := remotePointerFormat(t, r, f.bares[0]); got != formatid.Legacy(1) {
		t.Errorf("alpha remote pointer format = %s, want -1 (skipped push)", got)
	}
	for i := 1; i < len(f.bares); i++ {
		if got := remotePointerFormat(t, r, f.bares[i]); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
			t.Errorf("%s remote pointer format = %s, want cherenkov-1", f.clones[i], got.String())
		}
	}
}

func TestMigrateIgnoresUnpushedUserCommitOutsideMigration(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	// Mark alpha as already migrated and publish that pointer commit.
	pointerPath := filepath.Join(f.clones[0], ".trama-loomref.json")
	var doc map[string]any
	if err := json.Unmarshal(readFile(t, pointerPath), &doc); err != nil {
		t.Fatal(err)
	}
	doc["format"] = "cherenkov-1"
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pointerPath, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, r, f.clones[0], "add", "--", ".trama-loomref.json")
	run(t, r, f.clones[0], "commit", "-m", guard.SubjectMigrate, "-m", "Trama-Generated: true")
	run(t, r, f.clones[0], "push", "origin", "main")

	// Give alpha a user commit of its own, with no migration pending.
	write(t, f.clones[0], "user.txt", "user\n")
	run(t, r, f.clones[0], "add", "--", "user.txt")
	run(t, r, f.clones[0], "commit", "-m", "user: work")
	remoteHead := run(t, r, f.bares[0], "rev-parse", "main")

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if len(result.PushWarnings) != 0 {
		t.Errorf("push warnings = %+v, want none", result.PushWarnings)
	}
	if got := run(t, r, f.bares[0], "rev-parse", "main"); got != remoteHead {
		t.Errorf("alpha remote head = %s, want %s (user commit was pushed)", got, remoteHead)
	}
	for i := 1; i < len(f.bares); i++ {
		if got := remotePointerFormat(t, r, f.bares[i]); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
			t.Errorf("%s remote pointer format = %s, want cherenkov-1", f.clones[i], got.String())
		}
	}
}
