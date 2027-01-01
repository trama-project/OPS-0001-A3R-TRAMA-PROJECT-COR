package ops_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// backupFixture returns a project with state, manifest, knowledge and a pointer.
func backupFixture(t *testing.T, r gitx.Runner) (root string) {
	t.Helper()
	root = newProject(t, r, "")

	manifestPath := filepath.Join(root, "loom", "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Repos = append(manifest.Repos, format.Repo{
		Name: "api", URL: "https://github.com/x/api", Branch: "main", Knowledge: "main",
	})
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	pointer := format.Pointer{Format: formatid.Legacy(1), Loom: "https://github.com/x/loom"}
	pointerPath := filepath.Join(root, "repos", "api", ".trama-loomref.json")
	if err := os.MkdirAll(filepath.Dir(pointerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(pointerPath, pointer); err != nil {
		t.Fatal(err)
	}
	return root
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCreateBackupCopiesEverything(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := backupFixture(t, r)
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	result, err := ops.CreateBackup(r, root, now)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if result.Files != 4 {
		t.Errorf("files = %d, want 4", result.Files)
	}
	want := filepath.Join(root, ".trama", "backup", "20261130-100000")
	if result.Dir != want {
		t.Errorf("dir = %q, want %q", result.Dir, want)
	}

	originals := map[string]string{
		".trama/state.json":                  "state.json",
		"loom/loom.json":                     "loom.json",
		"loom/knowledge/main/knowledge.json": "knowledge.json",
		"repos/api/.trama-loomref.json":      "pointers/api.json",
	}
	for source, backup := range originals {
		if string(readFile(t, filepath.Join(root, filepath.FromSlash(source)))) !=
			string(readFile(t, filepath.Join(result.Dir, filepath.FromSlash(backup)))) {
			t.Errorf("%s differs from %s", source, backup)
		}
	}

	var manifest ops.BackupManifest
	if err := store.ReadJSON(filepath.Join(result.Dir, "manifest.json"), &manifest); err != nil {
		t.Fatalf("backup manifest: %v", err)
	}
	if manifest.Format != ops.BackupManifestFormat || len(manifest.Files) != 4 {
		t.Errorf("manifest = %+v", manifest)
	}
}

func TestBackupRetentionAndForeignFolders(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := backupFixture(t, r)
	base := filepath.Join(root, ".trama", "backup")

	for _, name := range []string{"20200101-000000-foreign", "20200101-000001", "20200101-000002"} {
		if err := os.MkdirAll(filepath.Join(base, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "20200101-000002", "manifest.json"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}

	start := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 6; i++ {
		if _, err := ops.CreateBackup(r, root, start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("CreateBackup %d: %v", i, err)
		}
	}

	for i := 1; i <= 5; i++ {
		name := start.Add(time.Duration(i) * time.Minute).Format("20060102-150405")
		if _, err := os.Stat(filepath.Join(base, name)); err != nil {
			t.Errorf("own backup %s is missing: %v", name, err)
		}
	}
	oldest := start.Format("20060102-150405")
	if _, err := os.Stat(filepath.Join(base, oldest)); !os.IsNotExist(err) {
		t.Errorf("the oldest own backup %s was not pruned", oldest)
	}
	for _, name := range []string{"20200101-000000-foreign", "20200101-000001", "20200101-000002"} {
		if _, err := os.Stat(filepath.Join(base, name)); err != nil {
			t.Errorf("foreign folder %s was removed: %v", name, err)
		}
	}
}

func TestRestoreBackup(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := backupFixture(t, r)

	statePath := filepath.Join(root, ".trama", "state.json")
	manifestPath := filepath.Join(root, "loom", "loom.json")
	knowledgePath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	pointerPath := filepath.Join(root, "repos", "api", ".trama-loomref.json")
	sources := []string{statePath, manifestPath, knowledgePath, pointerPath}
	before := map[string][]byte{}
	for _, path := range sources {
		before[path] = readFile(t, path)
	}

	result, err := ops.CreateBackup(r, root, time.Date(2026, 11, 30, 11, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}

	if err := os.WriteFile(statePath, []byte(`{"format":1,"createdWith":"broken"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pointerPath, []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := ops.RestoreBackup(r, root, result.Dir); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	for _, path := range sources {
		if string(readFile(t, path)) != string(before[path]) {
			t.Errorf("%s was not restored", path)
		}
	}
}

func TestCreateBackupIncludesLedger(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := backupFixture(t, r)
	ledgerRel := "knowledge/main/context/imported/ledger.json"
	ledgerContent := `{"format":1,"entries":[{"path":"knowledge/main/AGENTS.md","source":"api","from":"repo","kind":"imported","sha256":"sha256:x","imported_at":"2026-12-02T10:00:00Z","trama":"1.2.1","status":"pending"}]}`
	write(t, filepath.Join(root, "loom"), ledgerRel, ledgerContent)

	result, err := ops.CreateBackup(r, root, time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if got := string(readFile(t, filepath.Join(result.Dir, "ledger.json"))); got != ledgerContent {
		t.Errorf("ledger backup = %q", got)
	}
	var manifest ops.BackupManifest
	if err := store.ReadJSON(filepath.Join(result.Dir, "manifest.json"), &manifest); err != nil {
		t.Fatalf("backup manifest: %v", err)
	}
	found := false
	for _, file := range manifest.Files {
		if file.Source == "loom/"+ledgerRel && file.Backup == "ledger.json" {
			found = true
		}
	}
	if !found {
		t.Errorf("manifest does not include the ledger: %+v", manifest.Files)
	}
}

func TestRestoreLegacyBackupWithoutLedger(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := backupFixture(t, r)
	result, err := ops.CreateBackup(r, root, time.Date(2026, 12, 31, 11, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	var manifest ops.BackupManifest
	if err := store.ReadJSON(filepath.Join(result.Dir, "manifest.json"), &manifest); err != nil {
		t.Fatalf("backup manifest: %v", err)
	}
	// Simulate a backup created before the ledger was added to backups.
	var legacy []ops.BackupFile
	for _, file := range manifest.Files {
		if file.Backup != "ledger.json" {
			legacy = append(legacy, file)
		}
	}
	manifest.Files = legacy
	if err := store.WriteJSON(filepath.Join(result.Dir, "manifest.json"), manifest); err != nil {
		t.Fatal(err)
	}

	statePath := filepath.Join(root, ".trama", "state.json")
	before := readFile(t, statePath)
	if err := os.WriteFile(statePath, []byte(`{"format":1,"createdWith":"broken"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ops.RestoreBackup(r, root, result.Dir); err != nil {
		t.Fatalf("RestoreBackup legacy: %v", err)
	}
	if string(readFile(t, statePath)) != string(before) {
		t.Error("state.json was not restored from a legacy backup")
	}
}
