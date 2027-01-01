package migrate_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

type testDoc struct {
	Format formatid.ID `json:"format"`
	Trace  []string    `json:"trace,omitempty"`
}

func step(from int, marker string) migrate.Migration {
	return migrate.Migration{
		From: formatid.Legacy(from),
		To:   formatid.Legacy(from + 1),
		Apply: func(data []byte) ([]byte, error) {
			var doc testDoc
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, err
			}
			doc.Format = formatid.Legacy(from + 1)
			doc.Trace = append(doc.Trace, marker)
			return json.Marshal(doc)
		},
	}
}

func testRegistry(t *testing.T) *migrate.Registry {
	t.Helper()

	r := migrate.NewRegistry()
	r.SetSupported("test", formatid.Legacy(3))
	if err := r.Add("test", step(1, "one")); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("test", step(2, "two")); err != nil {
		t.Fatal(err)
	}
	return r
}

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func TestRunAppliesInOrder(t *testing.T) {
	r := testRegistry(t)

	out, changed, err := r.Run("test", []byte(`{"format":1}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}

	var doc testDoc
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != formatid.Legacy(3) {
		t.Errorf("format = %s, want -3", doc.Format.String())
	}
	if !slices.Equal(doc.Trace, []string{"one", "two"}) {
		t.Errorf("trace = %v, want [one two]", doc.Trace)
	}

	again, changed, err := r.Run("test", out)
	if err != nil {
		t.Fatalf("Run again: %v", err)
	}
	if changed {
		t.Error("changed = true on a current document, want false")
	}
	if !bytes.Equal(again, out) {
		t.Error("a current document changed")
	}
}

func TestCheck(t *testing.T) {
	r := testRegistry(t)

	status, err := r.Check("test", formatid.Legacy(1))
	if err != nil || status != migrate.NeedsMigration {
		t.Errorf("Check(1) = %v, %v; want NeedsMigration", status, err)
	}

	status, err = r.Check("test", formatid.Legacy(3))
	if err != nil || status != migrate.UpToDate {
		t.Errorf("Check(3) = %v, %v; want UpToDate", status, err)
	}

	_, err = r.Check("test", formatid.Legacy(4))
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	_, err = r.Check("test", formatid.Legacy(0))
	requireFailure(t, err, failure.CodeFormatInvalid, "error.format.invalid")
}

func TestDefaultRegistry(t *testing.T) {
	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	status, err := migrate.Check(migrate.KindManifest, cherenkov1)
	if err != nil || status != migrate.UpToDate {
		t.Errorf("Check(loom, cherenkov-1) = %v, %v; want UpToDate", status, err)
	}

	_, err = migrate.Check(migrate.KindManifest, formatid.ID{Family: "cherenkov", Version: 2})
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	in := []byte(`{"format":1,"name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":""}],"skills":{}}`)
	out, changed, err := migrate.Run(migrate.KindManifest, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !changed {
		t.Fatal("a format-1 manifest did not change")
	}
	var doc struct {
		Format formatid.ID `json:"format"`
		Repos  []struct {
			Knowledge string `json:"knowledge"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != cherenkov1 || doc.Repos[0].Knowledge != "main" {
		t.Fatalf("migrated manifest = %+v, want cherenkov-1 and knowledge main", doc)
	}
	again, changed, err := migrate.Run(migrate.KindManifest, out)
	if err != nil || changed || !bytes.Equal(again, out) {
		t.Fatalf("second run: changed=%v err=%v", changed, err)
	}

	_, _, err = migrate.Run(migrate.KindManifest, []byte(`{"format":"cherenkov-2"}`))
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestMissingMigration(t *testing.T) {
	r := migrate.NewRegistry()
	r.SetSupported("test", formatid.Legacy(3))
	if err := r.Add("test", step(1, "one")); err != nil {
		t.Fatal(err)
	}

	_, _, err := r.Run("test", []byte(`{"format":1}`))
	requireFailure(t, err, failure.CodeMigrateMissing, "error.migrate.missing")

	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if ferr.Params["kind"] != "test" || ferr.Params["from"] != "-2" {
		t.Errorf("params = %v", ferr.Params)
	}
}

func TestMigrationMustAdvance(t *testing.T) {
	cases := []struct {
		name  string
		apply func([]byte) ([]byte, error)
	}{
		{
			name: "does not advance",
			apply: func(data []byte) ([]byte, error) {
				return data, nil
			},
		},
		{
			name: "skips a version",
			apply: func([]byte) ([]byte, error) {
				return []byte(`{"format":3}`), nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := migrate.NewRegistry()
			r.SetSupported("test", formatid.Legacy(2))
			if err := r.Add("test", migrate.Migration{From: formatid.Legacy(1), To: formatid.Legacy(2), Apply: tc.apply}); err != nil {
				t.Fatal(err)
			}

			_, _, err := r.Run("test", []byte(`{"format":1}`))
			requireFailure(t, err, failure.CodeMigrateBroken, "error.migrate.broken")

			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal("not a failure error")
			}
			if ferr.Params["kind"] != "test" || ferr.Params["from"] != "-1" {
				t.Errorf("params = %v", ferr.Params)
			}
		})
	}
}

func TestRunFile(t *testing.T) {
	r := testRegistry(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")

	if err := os.WriteFile(path, []byte(`{"format":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := r.RunFile("test", path)
	if err != nil {
		t.Fatalf("RunFile: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc testDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != formatid.Legacy(3) || !slices.Equal(doc.Trace, []string{"one", "two"}) {
		t.Errorf("document = %#v", doc)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "doc.json" {
		t.Errorf("directory = %v, want only doc.json", entries)
	}

	changed, err = r.RunFile("test", path)
	if err != nil {
		t.Fatalf("RunFile again: %v", err)
	}
	if changed {
		t.Error("changed = true on a current file, want false")
	}

	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, raw) {
		t.Error("a current file was rewritten")
	}
}

func TestRunFileNotFound(t *testing.T) {
	r := testRegistry(t)
	path := filepath.Join(t.TempDir(), "missing.json")

	_, err := r.RunFile("test", path)
	requireFailure(t, err, failure.CodeStoreNotFound, "error.store.not_found")
}

func TestRunFileNewer(t *testing.T) {
	r := testRegistry(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")
	content := []byte(`{"format":4}`)

	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := r.RunFile("test", path)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, content) {
		t.Error("a newer file was modified")
	}
}

// projectFixture writes the four project files and one pointer at format 1.
func projectFixture(t *testing.T) (root, configPath string) {
	t.Helper()

	root = t.TempDir()
	configPath = filepath.Join(t.TempDir(), "config.json")
	files := map[string]string{
		filepath.Join(root, ".trama", "state.json"):                        `{"format":1,"createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join(root, "loom", "loom.json"):                           `{"format":1,"name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"main"}],"skills":{}}`,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"): `{"format":1,"skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
		filepath.Join(root, "repos", "api", ".trama-loomref.json"):         `{"format":1,"loom":"https://github.com/x/loom"}`,
		configPath: `{"format":1,"lang":"en"}`,
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, configPath
}

func TestPendingReportsEveryKind(t *testing.T) {
	r := migrate.NewRegistry()
	for _, kind := range []string{
		migrate.KindState, migrate.KindManifest, migrate.KindKnowledge,
		migrate.KindPointer, migrate.KindConfig,
	} {
		r.SetSupported(kind, formatid.Legacy(2))
	}
	root, configPath := projectFixture(t)

	files, err := r.Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	if len(files) != 5 {
		t.Fatalf("Pending = %d files, want 5: %+v", len(files), files)
	}
	kinds := map[string]bool{}
	for _, file := range files {
		kinds[file.Kind] = true
		if file.Status != migrate.NeedsMigration || file.Found != formatid.Legacy(1) || file.Supported != formatid.Legacy(2) {
			t.Errorf("%s status = %+v", file.Path, file)
		}
	}
	for _, kind := range []string{
		migrate.KindState, migrate.KindManifest, migrate.KindKnowledge,
		migrate.KindPointer, migrate.KindConfig,
	} {
		if !kinds[kind] {
			t.Errorf("kind %s was not reported", kind)
		}
	}
}

func TestPendingNewerIsReportedWithoutError(t *testing.T) {
	r := migrate.NewRegistry()
	root, configPath := projectFixture(t)

	path := filepath.Join(root, "loom", "loom.json")
	if err := os.WriteFile(path, []byte(`{"format":"cherenkov-2"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := r.Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	var found bool
	for _, file := range files {
		if file.Kind == migrate.KindManifest {
			found = true
			if file.Status != migrate.Newer {
				t.Errorf("manifest status = %v, want Newer", file.Status)
			}
		}
	}
	if !found {
		t.Error("the manifest was not reported")
	}
}

func TestEnsureNoPending(t *testing.T) {
	restore := migrate.SetDefault(migrate.NewRegistry())
	defer restore()

	root, _ := projectFixture(t)
	// Make every project file current first.
	for path, content := range map[string]string{
		filepath.Join(root, ".trama", "state.json"):                        `{"format":"cherenkov-1","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join(root, "loom", "loom.json"):                           `{"format":"cherenkov-1","name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"main"}],"skills":{}}`,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"): `{"format":"cherenkov-1","skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
		filepath.Join(root, "repos", "api", ".trama-loomref.json"):         `{"format":"cherenkov-1","loom":"https://github.com/x/loom"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		t.Fatalf("a current project reports pending: %v", err)
	}

	statePath := filepath.Join(root, ".trama", "state.json")
	if err := os.WriteFile(statePath, []byte(`{"format":1,"createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeMigratePending, "error.migrate.pending")
	var ferr *failure.Error
	if !errors.As(err, &ferr) || !strings.Contains(ferr.Params["files"], "state.json") {
		t.Errorf("files = %v", ferr)
	}
}

func TestEnsureNoPendingNewer(t *testing.T) {
	root, _ := projectFixture(t)
	path := filepath.Join(root, ".trama", "state.json")
	if err := os.WriteFile(path, []byte(`{"format":"cherenkov-2"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	err := migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestDefaultRegistryKnowsLedger(t *testing.T) {
	r := migrate.NewRegistry()
	if got := r.Supported(migrate.KindLedger); got != (formatid.ID{Family: "cherenkov", Version: 1}) {
		t.Errorf("ledger supported = %s, want cherenkov-1", got.String())
	}
}

func writeProjectFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPendingIncludesLayerKnowledgeAndLedger(t *testing.T) {
	r := migrate.NewRegistry()
	r.SetSupported(migrate.KindKnowledge, formatid.Legacy(2))
	r.SetSupported(migrate.KindLedger, formatid.Legacy(2))
	root, configPath := projectFixture(t)
	layer := filepath.Join(root, "loom", "knowledge", "backend", "knowledge.json")
	writeProjectFile(t, layer, `{"format":1,"skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	ledger := filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "ledger.json")
	writeProjectFile(t, ledger, `{"format":1,"entries":[]}`)

	files, err := r.Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	found := map[string]migrate.FileStatus{}
	for _, file := range files {
		found[file.Path] = file
	}
	for _, want := range []struct {
		path string
		kind string
	}{
		{layer, migrate.KindKnowledge},
		{ledger, migrate.KindLedger},
	} {
		file, ok := found[want.path]
		if !ok {
			t.Errorf("%s was not reported: %+v", want.path, files)
			continue
		}
		if file.Kind != want.kind || file.Status != migrate.NeedsMigration || file.Found != formatid.Legacy(1) || file.Supported != formatid.Legacy(2) {
			t.Errorf("%s = %+v", want.path, file)
		}
	}
}

func TestPendingMissingLedgerIsFine(t *testing.T) {
	r := migrate.NewRegistry()
	root, configPath := projectFixture(t)
	if _, err := r.Pending(root, configPath); err != nil {
		t.Fatalf("Pending without ledger: %v", err)
	}
}

func TestPendingInvalidLayerAndLedgerNamePath(t *testing.T) {
	r := migrate.NewRegistry()
	root, configPath := projectFixture(t)
	layer := filepath.Join(root, "loom", "knowledge", "backend", "knowledge.json")
	writeProjectFile(t, layer, `{"format":`)
	_, err := r.Pending(root, configPath)
	requireFailure(t, err, failure.CodeFormatInvalid, "error.format.invalid")
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Params["file"] != layer {
		t.Errorf("layer error params = %+v, want file %s", ferr, layer)
	}

	if err := os.Remove(layer); err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "ledger.json")
	writeProjectFile(t, ledger, `not json`)
	_, err = r.Pending(root, configPath)
	requireFailure(t, err, failure.CodeFormatInvalid, "error.format.invalid")
	if !errors.As(err, &ferr) || ferr.Params["file"] != ledger {
		t.Errorf("ledger error params = %+v, want file %s", ferr, ledger)
	}
}

func TestPendingSkipsDamagedMCPButReportsNewer(t *testing.T) {
	r := migrate.NewRegistry()
	root, configPath := projectFixture(t)
	badMain := filepath.Join(root, "loom", "knowledge", "main", "mcp", "bad.json")
	badLayer := filepath.Join(root, "loom", "knowledge", "backend", "mcp", "broken.json")
	writeProjectFile(t, badMain, `{"format":2,"type":"remote"`)
	writeProjectFile(t, badLayer, `not json`)

	files, err := r.Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending with damaged MCP: %v", err)
	}
	for _, file := range files {
		if file.Kind == migrate.KindMCP {
			t.Errorf("damaged MCP was reported as pending: %+v", file)
		}
	}

	newer := filepath.Join(root, "loom", "knowledge", "main", "mcp", "future.json")
	writeProjectFile(t, newer, `{"format":"cherenkov-2","type":"remote","url":"https://x/mcp"}`)
	files, err = r.Pending(root, configPath)
	if err != nil {
		t.Fatalf("Pending with newer MCP: %v", err)
	}
	found := false
	for _, file := range files {
		if file.Path == newer {
			found = true
			if file.Status != migrate.Newer {
				t.Errorf("newer MCP status = %v, want Newer", file.Status)
			}
		}
	}
	if !found {
		t.Errorf("newer MCP was not reported: %+v", files)
	}

	restore := migrate.SetDefault(r)
	defer restore()
	err = migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}
