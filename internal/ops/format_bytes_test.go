package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func requireCherenkovFormat(t *testing.T, data []byte) {
	t.Helper()
	text := string(data)
	if !strings.Contains(text, `"format": "cherenkov-1"`) {
		t.Errorf("format is not cherenkov-1: %s", text)
	}
}

func TestEveryFileTypeWritesCherenkovFormat(t *testing.T) {
	dir := t.TempDir()
	current := formatid.ID{Family: "cherenkov", Version: 1}

	manifest := format.Manifest{
		Format: format.SupportedManifestFormat, Name: "demo", Repos: []format.Repo{}, Skills: map[string]format.Skill{},
	}
	manifestPath := filepath.Join(dir, "loom.json")
	if err := store.WriteJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(manifestPath)
	requireCherenkovFormat(t, data)

	knowledge := format.Knowledge{
		Format: format.SupportedKnowledgeFormat, Skills: []string{}, Agents: []string{},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
	knowledgePath := filepath.Join(dir, "knowledge.json")
	if err := store.WriteJSON(knowledgePath, knowledge); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(knowledgePath)
	requireCherenkovFormat(t, data)

	pointer := format.Pointer{Format: format.SupportedPointerFormat, Loom: "https://github.com/x/loom"}
	pointerPath := filepath.Join(dir, ".trama-loomref.json")
	if err := store.WriteJSON(pointerPath, pointer); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(pointerPath)
	requireCherenkovFormat(t, data)

	state := format.State{
		Format: format.SupportedStateFormat, CreatedWith: "test",
		Agents: map[string]format.AgentState{}, Materialized: []format.Materialized{},
		ExcludeBlocks: []format.ExcludeBlock{},
	}
	statePath := filepath.Join(dir, "state.json")
	if err := store.WriteJSON(statePath, state); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(statePath)
	requireCherenkovFormat(t, data)

	cfgDir := filepath.Join(dir, "config")
	if err := config.Save(cfgDir, config.Config{Format: current, Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(config.Path(cfgDir))
	requireCherenkovFormat(t, data)

	loom := filepath.Join(dir, "loom")
	ledgerPath := filepath.Join(loom, filepath.FromSlash(ledger.Path))
	if err := os.MkdirAll(filepath.Dir(ledgerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Save(loom, ledger.Ledger{Format: current, Entries: []ledger.Entry{}}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(ledgerPath)
	requireCherenkovFormat(t, data)

	mcpData, err := mcp.Marshal(mcp.Definition{
		Format: current, Type: mcp.TypeLocal, Command: "npx",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireCherenkovFormat(t, mcpData)
}
