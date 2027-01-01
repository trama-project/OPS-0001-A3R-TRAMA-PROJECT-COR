package ops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestRemoveKnowledgeIgnoresOrdinaryJSONDocuments(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	if _, err := ops.NewKnowledge(root, "backend"); err != nil {
		t.Fatalf("NewKnowledge: %v", err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/backend/documents/x.json", `{"format":"utf-8"}`)

	result, err := ops.RemoveKnowledge(root, "backend", func([]string) (bool, error) { return true, nil }, allowFile)
	if err != nil {
		t.Fatalf("RemoveKnowledge with ordinary JSON document = %v, want success", err)
	}
	if result.Removed == 0 {
		t.Error("RemoveKnowledge removed no files")
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend")); !os.IsNotExist(err) {
		t.Errorf("the layer still exists: %v", err)
	}
}

func TestRemoveKnowledgeStillStopsUnknownMCP(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	if _, err := ops.NewKnowledge(root, "backend"); err != nil {
		t.Fatalf("NewKnowledge: %v", err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/db.json",
		`{"format":"casimir-1","type":"remote","url":"https://example.com/mcp"}`)

	_, err := ops.RemoveKnowledge(root, "backend", func([]string) (bool, error) { return true, nil }, allowFile)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend", "mcp", "db.json")); err != nil {
		t.Errorf("the MCP file disappeared: %v", err)
	}
}

func TestImportIgnoresOrdinaryJSONFormatFields(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	source := v0Source(t)
	const ordinary = `{"format":"utf-8","source":true}`
	write(t, source, "context/ordinary.json", ordinary)
	write(t, filepath.Join(root, "loom"), "knowledge/main/context/ordinary.json", `{"format":"utf-8"}`)
	write(t, filepath.Join(root, "loom"), "skills/alpha/SKILL.md", `{"format":"utf-8"}`)

	if _, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: source, From: "path", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("ApplyImport over ordinary JSON documents = %v, want success", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "context", "ordinary.json"))
	if err != nil || string(got) != `{"format":"utf-8"}` {
		t.Errorf("existing ordinary document = %q, %v; want it untouched", got, err)
	}
	imported := filepath.Join(root, "loom", "knowledge", "main", "context", "imported",
		filepath.Base(source), "context", "ordinary.json")
	if got, err := os.ReadFile(imported); err != nil || string(got) != ordinary {
		t.Errorf("imported document = %q, %v; want %q", got, err, ordinary)
	}
}
