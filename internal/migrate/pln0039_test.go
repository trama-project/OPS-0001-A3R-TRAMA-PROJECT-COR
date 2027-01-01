package migrate_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

func currentProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		filepath.Join(root, ".trama", "state.json"):                        `{"format":"cherenkov-1","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join(root, "loom", "loom.json"):                           `{"format":"cherenkov-1","name":"demo","repos":[],"skills":{}}`,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"): `{"format":"cherenkov-1","skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
	}
	for path, content := range files {
		writeProjectFile(t, path, content)
	}
	return root
}

func TestPendingReportsUnknownFamilyStatus(t *testing.T) {
	root := currentProject(t)
	path := filepath.Join(root, "loom", "loom.json")
	writeProjectFile(t, path, `{"format":"casimir-1","name":"demo","repos":[],"skills":{}}`)
	files, err := migrate.NewRegistry().PendingProject(root)
	if err != nil {
		t.Fatalf("PendingProject = %v", err)
	}
	found := false
	for _, file := range files {
		if file.Path == path {
			found = true
			if file.Status != migrate.Unknown {
				t.Errorf("manifest status = %v, want Unknown", file.Status)
			}
		}
	}
	if !found {
		t.Fatal("unknown manifest was not reported")
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		t.Errorf("EnsureNoPending unknown family = %v, want it to pass", err)
	}
}

func TestEnsureNoPendingUnknownMCPReadableAndUnreadable(t *testing.T) {
	root := currentProject(t)
	dir := filepath.Join(root, "loom", "knowledge", "main", "mcp")
	readable := filepath.Join(dir, "readable.json")
	writeProjectFile(t, readable, `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp"}`)
	if err := migrate.EnsureNoPending(root); err != nil {
		t.Errorf("EnsureNoPending readable unknown MCP = %v, want nil", err)
	}
	writeProjectFile(t, readable, `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp","extra":true}`)
	err := migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
}

func TestEnsureNoPendingStillStopsNewerKnownFamily(t *testing.T) {
	root := currentProject(t)
	writeProjectFile(t, filepath.Join(root, ".trama", "state.json"),
		`{"format":"cherenkov-2","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`)
	err := migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestConfigUnknownFamilyDoesNotBlockOrDisturb(t *testing.T) {
	root, configPath := projectFixture(t)
	// Make the project current so only the unknown-family config remains.
	for path, content := range map[string]string{
		filepath.Join(root, ".trama", "state.json"):                        `{"format":"cherenkov-1","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join(root, "loom", "loom.json"):                           `{"format":"cherenkov-1","name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"main"}],"skills":{}}`,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"): `{"format":"cherenkov-1","skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
		filepath.Join(root, "repos", "api", ".trama-loomref.json"):         `{"format":"cherenkov-1","loom":"https://github.com/x/loom"}`,
	} {
		writeProjectFile(t, path, content)
	}
	writeProjectFile(t, configPath, `{"format":"casimir-1","lang":"es"}`)
	files, err := migrate.NewRegistry().Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending = %v", err)
	}
	for _, file := range files {
		if file.Kind == migrate.KindConfig && file.Status != migrate.Unknown {
			t.Errorf("config status = %v, want Unknown", file.Status)
		}
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		t.Errorf("EnsureNoPending = %v, want nil", err)
	}
	raw, err := os.ReadFile(configPath)
	if err != nil || string(raw) != `{"format":"casimir-1","lang":"es"}` {
		t.Errorf("config changed: %q, %v", raw, err)
	}
}
