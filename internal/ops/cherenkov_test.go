package ops_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestRestoreBackupTakenBeforeMigration(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	write(t, root, ".trama/state.json", `{"format":1,"createdWith":"1.7.0","agents":{},"materialized":[],"excludeBlocks":[]}`)
	write(t, root, "loom/loom.json", "{\n    \"name\":\"demo\",\n    \"format\":2,\n    \"repos\":[{\"name\":\"api\",\"url\":\"https://github.com/x/api\",\"branch\":\"main\",\"knowledge\":\"main\"}],\n    \"skills\":{}\n}")
	write(t, root, "loom/knowledge/main/knowledge.json", `{"format":1,"skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`+"\n")
	write(t, root, "loom/knowledge/main/context/imported/ledger.json", `{"format":1,"entries":[]}`)
	pointer := `{"format":1,"loom":"https://github.com/x/loom?a=1&b=<2>"}`
	write(t, root, "repos/api/.trama-loomref.json", pointer)

	sources := []string{
		filepath.Join(root, ".trama", "state.json"),
		filepath.Join(root, "loom", "loom.json"),
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"),
		filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "ledger.json"),
		filepath.Join(root, "repos", "api", ".trama-loomref.json"),
	}
	before := map[string][]byte{}
	for _, path := range sources {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = raw
	}

	backup, err := ops.CreateBackup(r, root, time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	rawManifest, err := os.ReadFile(filepath.Join(backup.Dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Format != 1 || !strings.Contains(string(rawManifest), `"format": 1`) {
		t.Errorf("backup manifest = %s, want integer format 1", rawManifest)
	}

	for _, path := range sources {
		if err := os.WriteFile(path, []byte(`{"format":"cherenkov-1","changed":true}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := ops.RestoreBackup(r, root, backup.Dir); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	for _, path := range sources {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw, before[path]) {
			t.Errorf("%s was not restored byte for byte: %q, want %q", path, raw, before[path])
		}
	}
}

func TestRelocatePointerWritesCherenkovFormat(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	bare := newBare(t, r, "api")
	clone := filepath.Join(t.TempDir(), "api")
	run(t, r, "", "clone", "--", bare, clone)
	write(t, clone, ".trama-loomref.json", `{"format":1,"loom":"https://github.com/x/old-loom"}`)
	run(t, r, clone, "add", "--", ".trama-loomref.json")
	run(t, r, clone, "commit", "-m", "old pointer")

	g := guard.New(r, clone)
	g.SetURLPolicy(allowFile)
	changed, err := g.RelocatePointer("https://github.com/x/old-loom", "https://github.com/x/new-loom")
	if err != nil || !changed {
		t.Fatalf("RelocatePointer = %v, %v", changed, err)
	}
	raw, err := os.ReadFile(filepath.Join(clone, ".trama-loomref.json"))
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	want := formatid.ID{Family: "cherenkov", Version: 1}
	if header.Format != want {
		t.Errorf("pointer format = %s, want cherenkov-1 (%s)", header.Format, raw)
	}
}
