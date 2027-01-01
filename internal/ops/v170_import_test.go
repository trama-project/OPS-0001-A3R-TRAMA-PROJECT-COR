package ops_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func warningCodeCount(warnings []materialize.Warning, code string) int {
	count := 0
	for _, warning := range warnings {
		if warning.Code == code {
			count++
		}
	}
	return count
}

func canonicalMCP(t *testing.T, def string) string {
	t.Helper()
	parsed, err := mcp.Parse([]byte(def))
	if err != nil {
		t.Fatalf("parse canonical MCP: %v", err)
	}
	data, err := mcp.Marshal(parsed)
	if err != nil {
		t.Fatalf("marshal canonical MCP: %v", err)
	}
	return string(data)
}

func entryBySource(plan ops.ImportPlan, source string) (ops.ImportEntry, bool) {
	for _, entry := range plan.Entries {
		if entry.Source == source {
			return entry, true
		}
	}
	return ops.ImportEntry{}, false
}

func TestImportPathV0AdapterOrigin(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "knowledge-core")
	write(t, source, "AGENTS.md", "# old\n")
	write(t, source, "context/one.md", "one\n")
	write(t, source, "adapters/opencode/opencode.json", `{
  "permission": {"bash": {"rm -rf *": "deny", "git status": "allow"}},
  "mcp": {
    "servers": {
      "local-one": {"type": "local", "command": "npx", "environment": {"TOKEN": "local-secret-value"}},
      "remote-one": {"type": "remote", "url": "https://user:remote-secret-url@example.com/mcp", "headers": {"Authorization": "Bearer remote-secret-header"}}
    }
  }
}`)

	plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	for _, sourceKey := range []string{
		"adapters/opencode/opencode.json#local-one",
		"adapters/opencode/opencode.json#remote-one",
		"adapters/opencode/opencode.json#permission",
	} {
		if _, ok := entryBySource(plan, sourceKey); !ok {
			t.Errorf("plan lacks entry %q: %+v", sourceKey, plan.Entries)
		}
	}

	result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if warningCodeCount(result.Warnings, ops.WImportPermissions) != 1 {
		t.Errorf("warnings = %+v, want one %s", result.Warnings, ops.WImportPermissions)
	}
	loom := filepath.Join(root, "loom")
	for _, rel := range []string{
		"knowledge/main/mcp/local-one.json",
		"knowledge/main/mcp/remote-one.json",
		"knowledge/main/adapters/opencode/opencode.json",
	} {
		if _, err := os.Stat(filepath.Join(loom, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(loom, "knowledge", "main", "context", "imported", "knowledge-core")); !os.IsNotExist(err) {
		t.Errorf("unexpected imported copy for a v0 adapter with only permission and mcp: %v", err)
	}
	adapter := string(readFile(t, filepath.Join(loom, "knowledge", "main", "adapters", "opencode", "opencode.json")))
	var adapterJSON map[string]json.RawMessage
	if err := json.Unmarshal([]byte(adapter), &adapterJSON); err != nil {
		t.Fatalf("adapter json: %v\n%s", err, adapter)
	}
	if _, ok := adapterJSON["permission"]; !ok || len(adapterJSON) != 1 {
		t.Errorf("adapter = %s, want only permission", adapter)
	}
	local := string(readFile(t, filepath.Join(loom, "knowledge", "main", "mcp", "local-one.json")))
	if !strings.Contains(local, "${LOCAL_ONE_TOKEN}") || strings.Contains(local, "local-secret-value") {
		t.Errorf("local canonical = %s", local)
	}
	remote := string(readFile(t, filepath.Join(loom, "knowledge", "main", "mcp", "remote-one.json")))
	if !strings.Contains(remote, "${REMOTE_ONE_USER}") || !strings.Contains(remote, "${REMOTE_ONE_AUTHORIZATION}") ||
		strings.Contains(remote, "remote-secret-url") || strings.Contains(remote, "remote-secret-header") {
		t.Errorf("remote canonical = %s", remote)
	}
	entries, err := ops.ListImports(root, false)
	if err != nil {
		t.Fatal(err)
	}
	foundAdapter, foundMCP := false, false
	for _, entry := range entries {
		if entry.Path == "knowledge/main/adapters/opencode/opencode.json" {
			foundAdapter = true
		}
		if entry.Path == "knowledge/main/mcp/local-one.json" {
			foundMCP = true
		}
	}
	if !foundAdapter || !foundMCP {
		t.Errorf("ledger = %+v, want adapter and mcp entries", entries)
	}
}

func TestImportMCPDuplicateRows(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"main", "backend"} {
		into := into
		t.Run("into_"+into, func(t *testing.T) {
			t.Parallel()
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			if into != "main" {
				addLayer(t, root, into, format.Knowledge{
					Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
					Expose: format.Expose{Documents: []string{}, Tools: []string{}},
				}, map[string]string{})
			}
			source := filepath.Join(t.TempDir(), "known")
			write(t, source, "AGENTS.md", "# old\n")
			write(t, source, "context/a.md", "a\n")
			write(t, source, ".mcp.json", `{"mcpServers":{
				"same":{"url":"https://one.example.com/mcp"},
				"clash":{"url":"https://first.example.com/mcp"},
				"third":{"url":"https://third.example.com/mcp"}
			}}`)
			write(t, source, "adapters/opencode/opencode.json", `{
				"mcp":{"servers":{
					"same":{"type":"remote","url":"https://one.example.com/mcp"},
					"clash":{"type":"remote","url":"https://second.example.com/mcp"},
					"third":{"type":"remote","url":"https://second.example.com/mcp"}
				}}
			}`)
			write(t, source, "adapters/claude/.mcp.json", `{"mcpServers":{
				"third":{"url":"https://fourth.example.com/mcp"}
			}}`)

			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			checkEntry := func(src, action, suffix string) {
				t.Helper()
				entry, ok := entryBySource(plan, src)
				if !ok {
					t.Errorf("missing entry %q", src)
					return
				}
				if entry.Action != action {
					t.Errorf("%s action = %q, want %q", src, entry.Action, action)
				}
				if suffix != "" && !strings.HasSuffix(entry.Target, suffix) {
					t.Errorf("%s target = %q, want suffix %q", src, entry.Target, suffix)
				}
			}
			checkEntry(".mcp.json#same", ops.ImportCopy, "knowledge/"+into+"/mcp/same.json")
			checkEntry("adapters/opencode/opencode.json#same", ops.ImportSkipIdentical, "")
			checkEntry(".mcp.json#clash", ops.ImportCopy, "knowledge/"+into+"/mcp/clash.json")
			checkEntry("adapters/opencode/opencode.json#clash", ops.ImportConflict, "context/imported/known/mcp/clash.json")
			checkEntry(".mcp.json#third", ops.ImportCopy, "knowledge/"+into+"/mcp/third.json")
			checkEntry("adapters/opencode/opencode.json#third", ops.ImportConflict, "context/imported/known/mcp/third.json")
			checkEntry("adapters/claude/.mcp.json#third", ops.ImportConflict, "context/imported/known/mcp/third-2.json")

			applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			loom := filepath.Join(root, "loom")
			// clash conflict copy has the second content
			clashImported := string(readFile(t, filepath.Join(loom, "knowledge", into, "context", "imported", "known", "mcp", "clash.json")))
			if !strings.Contains(clashImported, "second.example.com") {
				t.Errorf("clash imported = %s", clashImported)
			}
			third2 := string(readFile(t, filepath.Join(loom, "knowledge", into, "context", "imported", "known", "mcp", "third-2.json")))
			if !strings.Contains(third2, "fourth.example.com") {
				t.Errorf("third-2 imported = %s", third2)
			}
		})
	}
}

func TestImportMCPDestinationAndMainRows(t *testing.T) {
	t.Parallel()
	t.Run("identical_to_destination", func(t *testing.T) {
		t.Parallel()
		for _, into := range []string{"main", "backend"} {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			if into != "main" {
				addLayer(t, root, into, format.Knowledge{
					Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
					Expose: format.Expose{Documents: []string{}, Tools: []string{}},
				}, map[string]string{})
			}
			const def = `{"format":2,"type":"remote","url":"https://same.example.com/mcp"}`
			write(t, filepath.Join(root, "loom"), "knowledge/"+into+"/mcp/srv.json", canonicalMCP(t, def))
			source := filepath.Join(t.TempDir(), "known")
			write(t, source, "AGENTS.md", "# old\n")
			write(t, source, "context/a.md", "a\n")
			write(t, source, ".mcp.json", `{"mcpServers":{"srv":{"url":"https://same.example.com/mcp"}}}`)
			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			if entry, ok := entryBySource(plan, ".mcp.json#srv"); !ok || entry.Action != ops.ImportSkipIdentical {
				t.Errorf("into %s entry = %+v, want skip-identical", into, entry)
			}
		}
	})
	t.Run("different_from_destination", func(t *testing.T) {
		t.Parallel()
		for _, into := range []string{"main", "backend"} {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			if into != "main" {
				addLayer(t, root, into, format.Knowledge{
					Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
					Expose: format.Expose{Documents: []string{}, Tools: []string{}},
				}, map[string]string{})
			}
			write(t, filepath.Join(root, "loom"), "knowledge/"+into+"/mcp/srv.json",
				`{"format":2,"type":"remote","url":"https://old.example.com/mcp"}`)
			source := filepath.Join(t.TempDir(), "known")
			write(t, source, "AGENTS.md", "# old\n")
			write(t, source, "context/a.md", "a\n")
			write(t, source, ".mcp.json", `{"mcpServers":{"srv":{"url":"https://new.example.com/mcp"}}}`)
			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			entry, ok := entryBySource(plan, ".mcp.json#srv")
			if !ok || entry.Action != ops.ImportConflict ||
				!strings.HasSuffix(entry.Target, "knowledge/"+into+"/context/imported/known/mcp/srv.json") {
				t.Errorf("into %s entry = %+v, want conflict to imported", into, entry)
			}
			applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			kept := string(readFile(t, filepath.Join(root, "loom", "knowledge", into, "mcp", "srv.json")))
			if !strings.Contains(kept, "old.example.com") {
				t.Errorf("destination was overwritten: %s", kept)
			}
		}
	})
	t.Run("layer_inherits_from_main_identical", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
			`{"format":2,"type":"remote","url":"https://shared.example.com/mcp"}`)
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "context/a.md", "a\n")
		write(t, source, ".mcp.json", `{"mcpServers":{"srv":{"url":"https://shared.example.com/mcp"}}}`)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		entry, ok := entryBySource(plan, ".mcp.json#srv")
		if !ok || entry.Action != ops.ImportSkipIdentical {
			t.Fatalf("entry = %+v, want skip-identical because main has it", entry)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend", "mcp", "srv.json")); !os.IsNotExist(err) {
			t.Errorf("the layer duplicated a server already in main: %v", err)
		}
	})
	t.Run("layer_copy_wins_over_main", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root, _ := newAgentProject(t, r)
		write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
			`{"format":2,"type":"remote","url":"https://main.example.com/mcp"}`)
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		assignKnowledge(t, root, "api", "backend")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "context/a.md", "a\n")
		write(t, source, ".mcp.json", `{"mcpServers":{"srv":{"url":"https://layer.example.com/mcp"}}}`)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		entry, ok := entryBySource(plan, ".mcp.json#srv")
		if !ok || entry.Action != ops.ImportCopy ||
			!strings.HasSuffix(entry.Target, "knowledge/backend/mcp/srv.json") {
			t.Fatalf("entry = %+v, want copy in the layer", entry)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		layerData := string(readFile(t, filepath.Join(root, "loom", "knowledge", "backend", "mcp", "srv.json")))
		if !strings.Contains(layerData, "layer.example.com") {
			t.Errorf("layer file = %s", layerData)
		}
		report, err := ops.Doctor(r, ops.DoctorOptions{
			Root: root, URLPolicy: allowFile,
			Probe: func(driver.Probe) (string, error) { return "", os.ErrNotExist },
		})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, finding := range report.Findings {
			if finding.Code == ops.DoctorKnowledgeShadowed && finding.Params["kind"] == "mcp" &&
				finding.Params["name"] == "srv" && finding.Params["layer"] == "backend" {
				found = true
			}
		}
		if !found {
			t.Errorf("doctor did not report knowledge.shadowed for the layer copy: %+v", report.Findings)
		}
	})
}

func TestImportMCPTwoLayersFromCommonOrigin(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "common")
	write(t, source, "AGENTS.md", "# old\n")
	write(t, source, "context/a.md", "a\n")
	write(t, source, ".mcp.json", `{"mcpServers":{"shared":{"url":"https://shared.example.com/mcp"}}}`)
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})

	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{})
	second := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
	entry, ok := entryBySource(second, ".mcp.json#shared")
	if !ok || entry.Action != ops.ImportSkipIdentical {
		t.Fatalf("second layer entry = %+v, want skip-identical", entry)
	}
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend", "mcp", "shared.json")); !os.IsNotExist(err) {
		t.Errorf("second layer repeated the main server: %v", err)
	}
}

func TestImportPermissionRows(t *testing.T) {
	t.Parallel()
	const sourcePerm = `{"permission":{"bash":{"z-last":"deny","a-first":"allow","m-mid":"ask"}}}`
	t.Run("copy_main_and_layer", func(t *testing.T) {
		t.Parallel()
		for _, into := range []string{"main", "backend"} {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			if into != "main" {
				addLayer(t, root, into, format.Knowledge{
					Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
					Expose: format.Expose{Documents: []string{}, Tools: []string{}},
				}, map[string]string{})
			}
			source := filepath.Join(t.TempDir(), "known")
			write(t, source, "AGENTS.md", "# old\n")
			write(t, source, "adapters/opencode/opencode.json", sourcePerm)
			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			entry, ok := entryBySource(plan, "adapters/opencode/opencode.json#permission")
			if !ok || entry.Action != ops.ImportCopy ||
				!strings.HasSuffix(entry.Target, "knowledge/"+into+"/adapters/opencode/opencode.json") {
				t.Fatalf("into %s entry = %+v, want copy to adapter", into, entry)
			}
			result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: into})
			if warningCodeCount(result.Warnings, ops.WImportPermissions) != 1 {
				t.Errorf("warnings = %+v, want %s once", result.Warnings, ops.WImportPermissions)
			}
			for _, warning := range result.Warnings {
				if warning.Code == ops.WImportPermissions {
					wantPath := "loom/knowledge/" + into + "/adapters/opencode/opencode.json"
					if warning.Params["path"] != wantPath {
						t.Errorf("permissions warning path = %q, want %q", warning.Params["path"], wantPath)
					}
				}
			}
			adapter := string(readFile(t, filepath.Join(root, "loom", "knowledge", into, "adapters", "opencode", "opencode.json")))
			assertOrder(t, adapter, []string{"z-last", "a-first", "m-mid"})
			var parsed map[string]json.RawMessage
			if err := json.Unmarshal([]byte(adapter), &parsed); err != nil {
				t.Fatalf("adapter json: %v", err)
			}
			if _, ok := parsed["permission"]; !ok || len(parsed) != 1 {
				t.Errorf("adapter = %s, want only permission", adapter)
			}
		}
	})
	t.Run("identical", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		write(t, filepath.Join(root, "loom"), "knowledge/main/adapters/opencode/opencode.json", `
		{ "permission": { "bash": { "z-last": "deny", "a-first": "allow", "m-mid": "ask" } } }
		`)
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", sourcePerm)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		entry, ok := entryBySource(plan, "adapters/opencode/opencode.json#permission")
		if !ok || entry.Action != ops.ImportSkipIdentical {
			t.Fatalf("entry = %+v, want skip-identical", entry)
		}
		result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if warningCodeCount(result.Warnings, ops.WImportPermissions) != 0 {
			t.Errorf("warnings = %+v, want no permissions warning when identical", result.Warnings)
		}
	})
	t.Run("conflict_keeps_target", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		const existing = `{"permission":{"bash":{"keep":"deny"}}}`
		write(t, filepath.Join(root, "loom"), "knowledge/main/adapters/opencode/opencode.json", existing+"\n")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", sourcePerm)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		entry, ok := entryBySource(plan, "adapters/opencode/opencode.json#permission")
		if !ok || entry.Action != ops.ImportConflict ||
			!strings.HasSuffix(entry.Target, "context/imported/known/adapters/opencode/opencode.json") {
			t.Fatalf("entry = %+v, want conflict proposal in imported", entry)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if got := string(readFile(t, filepath.Join(root, "loom", "knowledge", "main", "adapters", "opencode", "opencode.json"))); got != existing+"\n" {
			t.Errorf("target changed: %q", got)
		}
		proposal := string(readFile(t, filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "known", "adapters", "opencode", "opencode.json")))
		assertOrder(t, proposal, []string{"z-last", "a-first", "m-mid"})
	})
	t.Run("rest_keys_and_shared_conflict_file", func(t *testing.T) {
		t.Parallel()
		for _, conflict := range []bool{false, true} {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			if conflict {
				write(t, filepath.Join(root, "loom"), "knowledge/main/adapters/opencode/opencode.json",
					`{"permission":{"bash":{"keep":"deny"}}}`)
			}
			source := filepath.Join(t.TempDir(), "known")
			write(t, source, "AGENTS.md", "# old\n")
			write(t, source, "adapters/opencode/opencode.json", `{
				"$schema":"https://example.com/schema.json",
				"instructions":["AGENTS.md"],
				"model":"some-model",
				"plugin":["p1"],
				"permission":{"bash":{"z-last":"deny","first":"allow"}},
				"mcp":{"servers":{"db":{"type":"local","command":"npx","environment":{"DB_PASS":"secret-db-pass"}}}}
			}`)
			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
			var keys string
			legacy := 0
			for _, warning := range plan.Warnings {
				if warning.Code == ops.WImportLegacyAdapter {
					legacy++
					keys = warning.Params["keys"]
				}
			}
			if legacy != 1 || !strings.Contains(keys, "instructions") ||
				!strings.Contains(keys, "model") || !strings.Contains(keys, "plugin") ||
				strings.Contains(keys, "$schema") || strings.Contains(keys, "mcp") || strings.Contains(keys, "permission") {
				t.Fatalf("legacy warning keys = %q (count %d), warnings = %+v", keys, legacy, plan.Warnings)
			}
			applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
			importedPath := filepath.Join(root, "loom", "knowledge/main/context/imported/known/adapters/opencode/opencode.json")
			data := string(readFile(t, importedPath))
			if strings.Contains(data, "secret-db-pass") || strings.Contains(data, `"mcp"`) ||
				strings.Contains(data, "$schema") {
				t.Errorf("imported legacy adapter = %s", data)
			}
			var parsed map[string]json.RawMessage
			if err := json.Unmarshal([]byte(data), &parsed); err != nil {
				t.Fatalf("imported json: %v", err)
			}
			for _, key := range []string{"instructions", "model", "plugin"} {
				if _, ok := parsed[key]; !ok {
					t.Errorf("imported legacy adapter lost %q: %s", key, data)
				}
			}
			if conflict {
				if _, ok := parsed["permission"]; !ok {
					t.Errorf("conflict shared file lacks permission: %s", data)
				}
				assertOrder(t, data, []string{"z-last", "first"})
			} else if _, ok := parsed["permission"]; ok {
				t.Errorf("legacy copy includes permission without conflict: %s", data)
			}
		}
	})
	t.Run("only_schema_and_mcp_produce_no_entry", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", `{"$schema":"x","mcp":{"servers":{"a":{"type":"local","command":"npx"}}}}`)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if _, ok := entryBySource(plan, "adapters/opencode/opencode.json"); ok {
			t.Errorf("unexpected legacy entry: %+v", plan.Entries)
		}
		for _, warning := range plan.Warnings {
			if warning.Code == ops.WImportLegacyAdapter {
				t.Errorf("unexpected legacy warning: %+v", warning)
			}
		}
	})
}

func TestImportPermissionHTMLCharactersAndEquivalence(t *testing.T) {
	t.Parallel()
	const literalRules = `{"permission":{"bash":{"* > *":"deny","a && b":"allow","echo <x>":"ask"}}}`
	t.Run("reimport_same_source_keeps_literals_and_skips", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", literalRules)
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})

		adapterPath := filepath.Join(root, "loom", "knowledge", "main", "adapters", "opencode", "opencode.json")
		adapter := string(readFile(t, adapterPath))
		for _, want := range []string{`"* > *"`, `"a && b"`, `"echo <x>"`} {
			if !strings.Contains(adapter, want) {
				t.Errorf("loom adapter lacks literal %s:\n%s", want, adapter)
			}
		}
		for _, escaped := range []string{`\u003e`, `\u0026`, `\u003c`} {
			if strings.Contains(adapter, escaped) {
				t.Errorf("loom adapter escaped %s:\n%s", escaped, adapter)
			}
		}

		secondPlan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		entry, ok := entryBySource(secondPlan, "adapters/opencode/opencode.json#permission")
		if !ok || entry.Action != ops.ImportSkipIdentical {
			t.Fatalf("second import permission entry = %+v, want skip-identical", entry)
		}
		second := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if warningCodeCount(second.Warnings, ops.WImportConflict) != 0 {
			t.Errorf("second import warnings = %+v, want no %s", second.Warnings, ops.WImportConflict)
		}
		if warningCodeCount(second.Warnings, ops.WImportPermissions) != 0 {
			t.Errorf("second import warnings = %+v, want no %s", second.Warnings, ops.WImportPermissions)
		}
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "known")); !os.IsNotExist(err) {
			t.Errorf("second import created context/imported: %v", err)
		}
	})
	t.Run("escaped_existing_file_is_identical", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		const escaped = `{"permission":{"bash":{"* \u003e *":"deny","a \u0026\u0026 b":"allow","echo \u003cx\u003e":"ask"}}}`
		write(t, filepath.Join(root, "loom"), "knowledge/main/adapters/opencode/opencode.json", escaped)
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", literalRules)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		entry, ok := entryBySource(plan, "adapters/opencode/opencode.json#permission")
		if !ok || entry.Action != ops.ImportSkipIdentical {
			t.Fatalf("entry = %+v, want skip-identical for escaped existing file", entry)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if got := string(readFile(t, filepath.Join(root, "loom", "knowledge", "main", "adapters", "opencode", "opencode.json"))); got != escaped {
			t.Errorf("existing escaped adapter was changed: %s", got)
		}
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "known")); !os.IsNotExist(err) {
			t.Errorf("escaped identical file created context/imported: %v", err)
		}
	})
	t.Run("different_order_is_conflict", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		const reversed = `{"permission":{"bash":{"echo <x>":"ask","a && b":"allow","* > *":"deny"}}}`
		write(t, filepath.Join(root, "loom"), "knowledge/main/adapters/opencode/opencode.json", reversed)
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", literalRules)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		entry, ok := entryBySource(plan, "adapters/opencode/opencode.json#permission")
		if !ok || entry.Action != ops.ImportConflict ||
			!strings.HasSuffix(entry.Target, "context/imported/known/adapters/opencode/opencode.json") {
			t.Fatalf("entry = %+v, want conflict for different rule order", entry)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if got := string(readFile(t, filepath.Join(root, "loom", "knowledge", "main", "adapters", "opencode", "opencode.json"))); got != reversed {
			t.Errorf("conflict changed destination: %s", got)
		}
		proposal := string(readFile(t, filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "known", "adapters", "opencode", "opencode.json")))
		assertOrder(t, proposal, []string{"* > *", "a && b", "echo <x>"})
		if strings.Contains(proposal, `\u003e`) || strings.Contains(proposal, `\u0026`) {
			t.Errorf("proposal escaped HTML characters:\n%s", proposal)
		}
	})
}

func assertOrder(t *testing.T, content string, parts []string) {
	t.Helper()
	last := -1
	for _, part := range parts {
		idx := strings.Index(content, `"`+part+`"`)
		if idx < 0 {
			t.Errorf("content lacks %q:\n%s", part, content)
			continue
		}
		if idx <= last {
			t.Errorf("%q is out of order in:\n%s", part, content)
		}
		last = idx
	}
}

func TestImportInvalidOpenCodeJSONOmitted(t *testing.T) {
	t.Parallel()
	const broken = `{"mcp":{"servers":{"x":{"type":"remote","url":"https://bad-secret-host.example.com/mcp","headers":{"Authorization":"Bearer bad-secret-token"}}}}`
	t.Run("path_root", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		source := filepath.Join(t.TempDir(), "loose")
		write(t, source, "notes/a.txt", "a\n")
		write(t, source, "opencode.json", broken)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if _, ok := entryBySource(plan, "opencode.json"); ok {
			t.Errorf("invalid opencode.json was planned")
		}
		found := false
		for _, warning := range plan.Warnings {
			if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "opencode.json" {
				found = true
			}
		}
		if !found {
			t.Errorf("warnings = %+v, want W_MCP_INVALID with name opencode.json", plan.Warnings)
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge/main/context/imported/loose/opencode.json")); !os.IsNotExist(err) {
			t.Errorf("invalid opencode.json was copied: %v", err)
		}
		assertNoSecrets(t, filepath.Join(root, "loom"), "bad-secret-token", "bad-secret-host")
	})
	t.Run("v0_adapter", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "adapters/opencode/opencode.json", broken)
		plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		found := false
		for _, warning := range plan.Warnings {
			if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "adapters/opencode/opencode.json" {
				found = true
			}
		}
		if !found {
			t.Errorf("warnings = %+v, want W_MCP_INVALID with adapter path", plan.Warnings)
		}
		for _, entry := range plan.Entries {
			if strings.Contains(entry.Source, "opencode.json") {
				t.Errorf("invalid adapter was planned: %+v", entry)
			}
		}
		applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge/main/adapters/opencode/opencode.json")); !os.IsNotExist(err) {
			t.Errorf("invalid adapter was copied to the layer: %v", err)
		}
		assertNoSecrets(t, filepath.Join(root, "loom"), "bad-secret-token", "bad-secret-host")
	})
	t.Run("as_documents_and_tools", func(t *testing.T) {
		t.Parallel()
		for _, as := range []string{"documents", "tools"} {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, "")
			source := filepath.Join(t.TempDir(), "pkg")
			write(t, source, "sub/opencode.json", broken)
			write(t, source, "note.txt", "ok\n")
			plan := planImport(t, r, root, ops.ImportOptions{Source: source, From: "path", As: as})
			found := false
			for _, warning := range plan.Warnings {
				if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "sub/opencode.json" {
					found = true
				}
			}
			if !found {
				t.Errorf("%s warnings = %+v, want W_MCP_INVALID with full path", as, plan.Warnings)
			}
			for _, entry := range plan.Entries {
				if strings.HasSuffix(entry.Source, "opencode.json") {
					t.Errorf("%s planned invalid opencode.json: %+v", as, entry)
				}
			}
			applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", As: as})
			if _, err := os.Stat(filepath.Join(root, "loom", as, "pkg", "sub", "opencode.json")); !os.IsNotExist(err) {
				t.Errorf("%s copied invalid opencode.json: %v", as, err)
			}
			assertNoSecrets(t, filepath.Join(root, "loom"), "bad-secret-token", "bad-secret-host")
		}
	})
}

// assertNoSecrets walks dir and fails if any text contains one of the secrets.
func assertNoSecrets(t *testing.T, dir string, secrets ...string) {
	t.Helper()
	if dir == "" {
		return
	}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, secret := range secrets {
			if strings.Contains(string(data), secret) {
				t.Errorf("literal %q reached %s", secret, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestImportDryRunPlanMatchesApply(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := filepath.Join(t.TempDir(), "known")
	write(t, source, "AGENTS.md", "# old\n")
	write(t, source, "context/a.md", "a\n")
	write(t, source, "adapters/opencode/opencode.json", `{
		"permission":{"bash":{"z-last":"deny","a-first":"allow"}},
		"instructions":["AGENTS.md"],
		"mcp":{"servers":{
			"local":{"type":"local","command":"npx","environment":{"X":"evil-secret"}},
			"remote":{"type":"remote","url":"https://evil-remote.example.com/mcp"}
		}}
	}`)
	loom := filepath.Join(root, "loom")
	var before []string
	_ = filepath.WalkDir(loom, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(loom, path)
			before = append(before, filepath.ToSlash(rel))
		}
		return nil
	})

	dry, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: source, From: "path", DryRun: true, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	var afterDry []string
	_ = filepath.WalkDir(loom, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(loom, path)
			afterDry = append(afterDry, filepath.ToSlash(rel))
		}
		return nil
	})
	if !reflect.DeepEqual(before, afterDry) {
		t.Errorf("dry-run wrote files:\nbefore=%v\nafter=%v", before, afterDry)
	}

	applied := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if !reflect.DeepEqual(dry.Plan.Entries, applied.Plan.Entries) {
		t.Errorf("plan differs:\ndry=%+v\napplied=%+v", dry.Plan.Entries, applied.Plan.Entries)
	}
}

func TestImportPermissionOrderMaterialized(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	source := filepath.Join(t.TempDir(), "known")
	write(t, source, "AGENTS.md", "# old\n")
	write(t, source, "adapters/opencode/opencode.json", `{
		"permission":{"bash":{"z-last":"deny","a-first":"allow","m-mid":"ask"}}
	}`)
	applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	loomAdapter := string(readFile(t, filepath.Join(root, "loom", "knowledge/main/adapters/opencode/opencode.json")))
	assertOrder(t, loomAdapter, []string{"z-last", "a-first", "m-mid"})
	materialized := string(readFile(t, filepath.Join(root, "repos", "api", "opencode.json")))
	assertOrder(t, materialized, []string{"z-last", "a-first", "m-mid"})
}
