package ops_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

var cherenkov1ID = formatid.ID{Family: "cherenkov", Version: 1}

func backupDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".trama", "backup"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func localHead(t *testing.T, r gitx.Runner, dir string) string {
	t.Helper()
	return run(t, r, dir, "rev-parse", "HEAD")
}

func remoteMainHead(t *testing.T, r gitx.Runner, dir string) string {
	t.Helper()
	out := run(t, r, dir, "ls-remote", "origin", "refs/heads/main")
	fields := strings.Fields(out)
	if len(fields) == 0 {
		t.Fatalf("ls-remote returned %q", out)
	}
	return fields[0]
}

func makeLoomBehind(t *testing.T, r gitx.Runner, root string) {
	t.Helper()
	loom := filepath.Join(root, "loom")
	other := filepath.Join(t.TempDir(), "other")
	loomURL := run(t, r, loom, "remote", "get-url", "origin")
	run(t, r, "", "clone", "--", loomURL, other)
	write(t, other, "documents/remote-p6.md", "remote\n")
	run(t, r, other, "add", "-A")
	run(t, r, other, "commit", "-m", "docs: remote p6", "-m", ops.LoomGeneratedTrailer)
	run(t, r, other, "push", "origin", "main")
}

func setFailingPushURL(t *testing.T, r gitx.Runner, clone string) (restore func()) {
	t.Helper()
	original := run(t, r, clone, "remote", "get-url", "origin")
	missing := fileURL(filepath.Join(t.TempDir(), "missing.git"))
	run(t, r, clone, "remote", "set-url", "--push", "origin", missing)
	return func() {
		run(t, r, clone, "remote", "set-url", "--push", "origin", original)
	}
}

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func requireSameDir(t *testing.T, name string, before, after map[string]string) {
	t.Helper()
	if reflect.DeepEqual(before, after) {
		return
	}
	for path, content := range before {
		if after[path] != content {
			t.Errorf("%s changed %s", name, path)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s added %s", name, path)
		}
	}
}

// setupCurrentProject creates a project whose project files are already in the
// current format and whose loom changes have been published.
func setupCurrentProject(t *testing.T, r gitx.Runner) (root, clone string) {
	t.Helper()
	root, clone = cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()
	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("first MigrateProject: %v", err)
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	return root, clone
}

func TestPendingWithoutLoomFilesSkipsDirtyAndBehindLoom(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	for _, pendingKind := range []string{"state", "config"} {
		for _, loomState := range []string{"dirty", "behind"} {
			t.Run(pendingKind+"/"+loomState, func(t *testing.T) {
				root, _ := cleanProject(t, r)
				cfgPath := filepath.Join(t.TempDir(), "config.json")
				if pendingKind == "config" {
					if err := os.WriteFile(cfgPath, []byte(`{"format":1,"lang":"en"}`), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				opts := ops.MigrateOptions{Root: root}
				if pendingKind == "config" {
					opts.ConfigPath = cfgPath
				}
				if _, err := migrateProject(t, r, opts); err != nil {
					t.Fatalf("first MigrateProject: %v", err)
				}
				if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
					t.Fatalf("PushLoom: %v", err)
				}
				if pendingKind == "state" {
					downgradeFormat(t, filepath.Join(root, ".trama", "state.json"))
				} else {
					downgradeFormat(t, cfgPath)
				}
				loom := filepath.Join(root, "loom")
				loomHead := localHead(t, r, loom)
				if loomState == "dirty" {
					write(t, loom, "documents/local-dirty.md", "dirty\n")
				} else {
					makeLoomBehind(t, r, root)
				}
				opts.Root = root
				result, err := migrateProject(t, r, opts)
				if err != nil {
					t.Fatalf("MigrateProject with %s pending and %s loom: %v", pendingKind, loomState, err)
				}
				if result.UpToDate || result.Migrated != 1 || len(result.Files) != 1 || result.Files[0].Kind != pendingKind {
					t.Fatalf("result = %+v, want one %s file migrated", result, pendingKind)
				}
				target := filepath.Join(root, ".trama", "state.json")
				if pendingKind == "config" {
					target = cfgPath
				}
				if got := fileFormat(t, target); got != cherenkov1ID {
					t.Errorf("%s format = %s, want cherenkov-1", pendingKind, got.String())
				}
				if got := localHead(t, r, loom); got != loomHead {
					t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
				}
			})
		}
	}
}

func TestNothingPendingBehindLoomIsUpToDate(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := setupCurrentProject(t, r)
	loom := filepath.Join(root, "loom")
	loomHead := localHead(t, r, loom)
	makeLoomBehind(t, r, root)

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if !result.UpToDate || result.Migrated != 0 || result.Backup != "" {
		t.Fatalf("result = %+v", result)
	}
	if got := localHead(t, r, loom); got != loomHead {
		t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
	}
}

func TestDryRunNetworkPendingOnlyWithPendingLoomFile(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	root, _ := cleanProject(t, r)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"format":1,"lang":"en"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root, ConfigPath: cfgPath, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run with loom pending: %v", err)
	}
	if !result.NetworkPending {
		t.Error("NetworkPending = false with a pending loom file")
	}

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root, ConfigPath: cfgPath}); err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	downgradeFormat(t, cfgPath)
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root, ConfigPath: cfgPath, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run with config pending: %v", err)
	}
	if result.NetworkPending {
		t.Error("NetworkPending = true with only config pending")
	}
	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root, ConfigPath: cfgPath}); err != nil {
		t.Fatalf("migrate config: %v", err)
	}
	downgradeFormat(t, filepath.Join(root, ".trama", "state.json"))
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root, ConfigPath: cfgPath, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run with state pending: %v", err)
	}
	if result.NetworkPending {
		t.Error("NetworkPending = true with only state pending")
	}
}

func TestUpToDateRetriesFailedMigrationPushAndWarns(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, clone := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	remoteBefore := remoteMainHead(t, r, clone)
	restorePush := setFailingPushURL(t, r, clone)
	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if len(result.PushWarnings) != 1 || result.PushWarnings[0].Code != guard.WarningPushFailed ||
		result.PushWarnings[0].Params["repo"] != "api" {
		t.Fatalf("push warnings = %+v, want W_PUSH_FAILED for api", result.PushWarnings)
	}
	if got := remoteMainHead(t, r, clone); got != remoteBefore {
		t.Errorf("remote moved after failed push: %s -> %s", remoteBefore, got)
	}
	localHeadAfterMigrate := localHead(t, r, clone)
	if localHeadAfterMigrate == remoteBefore {
		t.Error("the migration did not commit the pointer")
	}
	backups := backupDirs(t, root)

	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("up-to-date MigrateProject: %v", err)
	}
	if !result.UpToDate || result.Migrated != 0 {
		t.Fatalf("result = %+v, want up to date", result)
	}
	if len(result.PushWarnings) != 1 || result.PushWarnings[0].Code != guard.WarningPushFailed ||
		result.PushWarnings[0].Params["repo"] != "api" {
		t.Fatalf("up-to-date push warnings = %+v, want W_PUSH_FAILED for api", result.PushWarnings)
	}
	if got := backupDirs(t, root); !reflect.DeepEqual(got, backups) {
		t.Errorf("up-to-date run created a backup: %v -> %v", backups, got)
	}

	restorePush()
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("up-to-date MigrateProject after fixing push: %v", err)
	}
	if !result.UpToDate || len(result.PushWarnings) != 0 {
		t.Fatalf("result = %+v, want up to date without warnings", result)
	}
	if got := remoteMainHead(t, r, clone); got != localHeadAfterMigrate {
		t.Errorf("remote head = %s, want %s", got, localHeadAfterMigrate)
	}
	if got := backupDirs(t, root); !reflect.DeepEqual(got, backups) {
		t.Errorf("publishing retry created a backup: %v -> %v", backups, got)
	}
}

func TestUpToDateSkipsPushWithForeignCommit(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, clone := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	remoteBefore := remoteMainHead(t, r, clone)
	restorePush := setFailingPushURL(t, r, clone)
	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if len(result.PushWarnings) != 1 {
		t.Fatalf("first push warnings = %+v, want one", result.PushWarnings)
	}
	restorePush()
	write(t, clone, "user.txt", "user\n")
	run(t, r, clone, "add", "--", "user.txt")
	run(t, r, clone, "commit", "-m", "user: work")

	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("up-to-date MigrateProject: %v", err)
	}
	if !result.UpToDate {
		t.Fatalf("result = %+v, want up to date", result)
	}
	if len(result.PushWarnings) != 1 {
		t.Fatalf("push warnings = %+v, want one skip", result.PushWarnings)
	}
	warning := result.PushWarnings[0]
	if warning.Code != guard.WarningPushSkipped || warning.Params["repo"] != "api" || warning.Reason != guard.ReasonForeignCommits {
		t.Errorf("warning = %+v, want W_PUSH_SKIPPED foreign-commits for api", warning)
	}
	if got := remoteMainHead(t, r, clone); got != remoteBefore {
		t.Errorf("remote head = %s, want %s (foreign commit was pushed)", got, remoteBefore)
	}
}

func TestUpToDateDryRunDoesNotPushThenRerunPublishes(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, clone := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	remoteBefore := remoteMainHead(t, r, clone)
	restorePush := setFailingPushURL(t, r, clone)
	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	restorePush()
	localHeadAfterMigrate := localHead(t, r, clone)

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run MigrateProject: %v", err)
	}
	if !result.UpToDate || len(result.PushWarnings) != 0 {
		t.Fatalf("dry-run result = %+v, want up to date without warnings", result)
	}
	if got := remoteMainHead(t, r, clone); got != remoteBefore {
		t.Errorf("dry-run pushed the pointer: remote %s -> %s", remoteBefore, got)
	}

	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("real MigrateProject: %v", err)
	}
	if !result.UpToDate || len(result.PushWarnings) != 0 {
		t.Fatalf("result = %+v, want up to date without warnings", result)
	}
	if got := remoteMainHead(t, r, clone); got != localHeadAfterMigrate {
		t.Errorf("remote head = %s, want %s", got, localHeadAfterMigrate)
	}
}

func TestUpToDateNoUpstreamBranchWarnsUnpublishedMigration(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, clone := setupCurrentProject(t, r)

	run(t, r, clone, "checkout", "--no-track", "-b", "topic")
	run(t, r, clone, "commit", "--allow-empty", "-m", guard.SubjectMigrate, "-m", "Trama-Generated: true")

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if !result.UpToDate {
		t.Fatalf("result = %+v, want up to date", result)
	}
	if len(result.PushWarnings) != 1 {
		t.Fatalf("push warnings = %+v, want one skip", result.PushWarnings)
	}
	warning := result.PushWarnings[0]
	if warning.Code != guard.WarningPushSkipped || warning.Params["repo"] != "api" || warning.Reason != guard.ReasonNoUpstream {
		t.Errorf("warning = %+v, want W_PUSH_SKIPPED no-upstream for api", warning)
	}
}

func TestUnpushedMigrationIgnoresPublishedNoUpstreamBranch(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root}); err != nil {
		t.Fatalf("first MigrateProject: %v", err)
	}
	if _, err := pushLoom(t, r, f.root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}

	alpha := f.clones[0]
	run(t, r, alpha, "checkout", "--no-track", "-b", "topic")
	run(t, r, alpha, "commit", "--allow-empty", "-m", guard.SubjectMigrate, "-m", "Trama-Generated: true")
	run(t, r, alpha, "push", "origin", "topic:topic")

	gamma := f.clones[2]
	downgradeFormat(t, filepath.Join(gamma, ".trama-loomref.json"))
	run(t, r, gamma, "add", "--", ".trama-loomref.json")
	run(t, r, gamma, "commit", "-m", "legacy pointer again")
	run(t, r, gamma, "push", "origin", "main")

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err != nil {
		t.Fatalf("MigrateProject: %v", err)
	}
	if len(result.PushWarnings) != 0 {
		t.Errorf("push warnings = %+v, want none for a published branch without upstream", result.PushWarnings)
	}
	if got := remotePointerFormat(t, r, f.bares[2]); got != cherenkov1ID {
		t.Errorf("gamma remote pointer format = %s, want cherenkov-1", got.String())
	}
}

func TestUpToDateLoomUnpublishedAndClearedByPush(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("first MigrateProject: %v", err)
	}
	backups := backupDirs(t, root)
	treeBefore := snapshotDir(t, root)

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("up-to-date MigrateProject: %v", err)
	}
	if !result.UpToDate || !result.LoomUnpublished {
		t.Fatalf("result = %+v, want up to date with LoomUnpublished", result)
	}

	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run up-to-date MigrateProject: %v", err)
	}
	if !result.UpToDate || !result.LoomUnpublished {
		t.Fatalf("dry-run result = %+v, want up to date with LoomUnpublished", result)
	}
	requireSameDir(t, "dry-run", treeBefore, snapshotDir(t, root))
	if got := backupDirs(t, root); !reflect.DeepEqual(got, backups) {
		t.Errorf("dry-run created a backup: %v -> %v", backups, got)
	}

	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject after push: %v", err)
	}
	if !result.UpToDate || result.LoomUnpublished {
		t.Fatalf("result after push = %+v, want up to date without LoomUnpublished", result)
	}

	loom := filepath.Join(root, "loom")
	write(t, loom, "knowledge/main/AGENTS.md", "foreign change\n")
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject with foreign loom change: %v", err)
	}
	if !result.UpToDate || result.LoomUnpublished {
		t.Fatalf("result with foreign change = %+v, want up to date without LoomUnpublished", result)
	}

	knowledgePath := filepath.Join(loom, "knowledge", "main", "knowledge.json")
	raw := readFile(t, knowledgePath)
	if err := os.WriteFile(knowledgePath, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err = migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject with same-format knowledge change: %v", err)
	}
	if !result.UpToDate || result.LoomUnpublished {
		t.Fatalf("result with same-format change = %+v, want up to date without LoomUnpublished", result)
	}
}

func TestLoomUnpublishedDetectsEveryFormatFile(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("first MigrateProject: %v", err)
	}
	loom := filepath.Join(root, "loom")
	write(t, loom, "knowledge/extra/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	write(t, loom, "knowledge/main/mcp/db.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	write(t, loom, "knowledge/main/context/imported/ledger.json", `{"format":"cherenkov-1","entries":[]}`)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}

	paths := []string{
		"loom.json",
		"knowledge/main/knowledge.json",
		"knowledge/extra/knowledge.json",
		"knowledge/main/mcp/db.json",
		"knowledge/main/context/imported/ledger.json",
	}
	for _, rel := range paths {
		t.Run(rel, func(t *testing.T) {
			path := filepath.Join(loom, filepath.FromSlash(rel))
			current := readFile(t, path)
			var doc map[string]any
			if err := json.Unmarshal(current, &doc); err != nil {
				t.Fatal(err)
			}
			doc["format"] = 1
			old, err := json.MarshalIndent(doc, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, append(old, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, r, loom, "add", "--", rel)
			run(t, r, loom, "commit", "-m", "old format "+rel)
			if err := os.WriteFile(path, current, 0o644); err != nil {
				t.Fatal(err)
			}

			result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
			if err != nil {
				t.Fatalf("MigrateProject: %v", err)
			}
			if !result.UpToDate || !result.LoomUnpublished {
				t.Errorf("result = %+v, want up to date with LoomUnpublished", result)
			}

			run(t, r, loom, "add", "--", rel)
			run(t, r, loom, "commit", "-m", "new format "+rel)
		})
	}

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("clean MigrateProject: %v", err)
	}
	if !result.UpToDate || result.LoomUnpublished {
		t.Errorf("clean result = %+v, want up to date without LoomUnpublished", result)
	}
}

func TestLoomUnpublishedReadErrorDoesNotStopMigrate(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	if _, err := migrateProject(t, r, ops.MigrateOptions{Root: root}); err != nil {
		t.Fatalf("first MigrateProject: %v", err)
	}
	loom := filepath.Join(root, "loom")
	mcpPath := filepath.Join(loom, "knowledge", "main", "mcp", "db.json")
	write(t, loom, "knowledge/main/mcp/db.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if err := os.WriteFile(mcpPath, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
	if err != nil {
		t.Fatalf("MigrateProject with damaged MCP file: %v", err)
	}
	if !result.UpToDate || result.LoomUnpublished {
		t.Errorf("result = %+v, want up to date without LoomUnpublished", result)
	}
}

func TestPartialCommitFailureRerunWithoutPublishingLoom(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	f := newThreeRepoProject(t, r)
	restore := migrate.SetDefault(migrationRegistry(t, 2))
	defer restore()

	installFailingHook(t, f.clones[1])
	first, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err == nil || !failure.Is(err, failure.CodeMigrateFailed) || first.Backup == "" {
		t.Fatalf("first MigrateProject = %+v, %v; want E_MIGRATE_FAILED", first, err)
	}
	if got := fileFormat(t, filepath.Join(f.clones[0], ".trama-loomref.json")); got != cherenkov1ID {
		t.Fatalf("alpha pointer format after partial failure = %s, want cherenkov-1", got.String())
	}

	loom := filepath.Join(f.root, "loom")
	loomBefore := snapshotDir(t, loom)
	loomHeadBefore := localHead(t, r, loom)
	backupsBefore := backupDirs(t, f.root)
	if err := os.Remove(filepath.Join(f.clones[1], ".git", "hooks", "pre-commit")); err != nil {
		t.Fatal(err)
	}

	result, err := migrateProject(t, r, ops.MigrateOptions{Root: f.root})
	if err != nil {
		t.Fatalf("rerun MigrateProject: %v", err)
	}
	if result.UpToDate || result.Migrated != 2 || len(result.PushWarnings) != 0 {
		t.Fatalf("result = %+v, want two pointers migrated without warnings", result)
	}
	requireSameDir(t, "loom", loomBefore, snapshotDir(t, loom))
	if got := localHead(t, r, loom); got != loomHeadBefore {
		t.Errorf("loom HEAD moved %s -> %s", loomHeadBefore, got)
	}
	if got := backupDirs(t, f.root); len(got) != len(backupsBefore)+1 {
		t.Errorf("backups = %v, want one new backup after %v", got, backupsBefore)
	}
	for i, clone := range f.clones {
		if got := fileFormat(t, filepath.Join(clone, ".trama-loomref.json")); got != cherenkov1ID {
			t.Errorf("%s pointer format = %s, want cherenkov-1", clone, got.String())
		}
		if got := remotePointerFormat(t, r, f.bares[i]); got != cherenkov1ID {
			t.Errorf("%s remote pointer format = %s, want cherenkov-1", clone, got.String())
		}
	}
}

func TestMigrationRepetitionKeepsBytesAndBackups(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := setupCurrentProject(t, r)

	before := snapshotDir(t, root)
	backups := backupDirs(t, root)
	for i := 0; i < 2; i++ {
		result, err := migrateProject(t, r, ops.MigrateOptions{Root: root})
		if err != nil {
			t.Fatalf("rerun %d: %v", i+1, err)
		}
		if !result.UpToDate || result.Migrated != 0 || result.Backup != "" || len(result.PushWarnings) != 0 {
			t.Fatalf("rerun %d result = %+v", i+1, result)
		}
	}
	requireSameDir(t, "rerun", before, snapshotDir(t, root))
	if got := backupDirs(t, root); !reflect.DeepEqual(got, backups) {
		t.Errorf("reruns changed backups: %v -> %v", backups, got)
	}
}
