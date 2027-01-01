package ops_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func showVars(entry ops.MCPShowEntry) map[string]ops.MCPShowVariable {
	out := map[string]ops.MCPShowVariable{}
	for _, variable := range entry.Variables {
		out[variable.Name] = variable
	}
	return out
}

func decodeShownDefinition(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	if !json.Valid(raw) {
		t.Fatalf("definition is not valid JSON:\n%s", raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("definition JSON: %v\n%s", err, raw)
	}
	return out
}

func TestPln0036ShowMCPStatesValuesAndTranslations(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/local.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["${TRAMA_LOOM}/x", "--p=${PRESENT}", "--e=${EMPTY}", "--m=${MISSING}", "--lit=sk-invented-literal-3606-\u009b\u202e&<>"],
  "env": {"P": "${PRESENT}", "E": "${EMPTY}", "M": "${MISSING}"}
}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/${PRESENT}/${EMPTY}/${MISSING}",
  "headers": {"Authorization": "Bearer ${PRESENT}", "X-M": "${MISSING}"}
}`)
	values := map[string]struct {
		value string
		ok    bool
	}{
		"PRESENT": {"invented-ops-value-3606", true},
		"EMPTY":   {"", true},
		"MISSING": {"", false},
		"OTHER":   {"invented-other-3606", true},
	}
	envValue := func(name string) (string, bool) {
		item := values[name]
		return item.value, item.ok
	}

	hidden, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Layer: "main",
		MCP:       ops.MCPOptions{GOOS: "linux", EnvValue: envValue},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ShowMCP hidden: %v", err)
	}
	if hidden.Name != "" || len(hidden.Entries) != 2 {
		t.Fatalf("hidden = %+v", hidden)
	}
	if hidden.Entries[0].Name != "local" || hidden.Entries[1].Name != "remote" {
		t.Errorf("entries not sorted by name: %+v", hidden.Entries)
	}
	for _, entry := range hidden.Entries {
		if len(entry.Claude) != 0 || len(entry.OpenCode) != 0 || len(entry.DisplayClaude) != 0 || len(entry.DisplayOpenCode) != 0 {
			t.Errorf("show without name has translations: %+v", entry)
		}
		if strings.Contains(string(entry.DisplayDefinition), "invented-ops-value-3606") {
			t.Errorf("hidden definition leaked value:\n%s", entry.DisplayDefinition)
		}
		for _, variable := range entry.Variables {
			if variable.Value != "" {
				t.Errorf("hidden result kept value for %s", variable.Name)
			}
		}
	}
	local := hidden.Entries[0]
	vars := showVars(local)
	if v := vars["PRESENT"]; !v.Defined || !v.Set || v.State != "[DEFINED - SET]" {
		t.Errorf("PRESENT = %+v", v)
	}
	if v := vars["EMPTY"]; !v.Defined || v.Set || v.State != "[DEFINED - UNSET]" {
		t.Errorf("EMPTY = %+v", v)
	}
	if v := vars["MISSING"]; v.Defined || v.Set || v.State != "[UNDEFINED - UNSET]" {
		t.Errorf("MISSING = %+v", v)
	}
	def := decodeShownDefinition(t, local.DisplayDefinition)
	args, _ := def["args"].([]any)
	if len(args) != 5 || args[0] != "${TRAMA_LOOM}/x" ||
		args[1] != "--p=PRESENT [DEFINED - SET]" ||
		args[2] != "--e=EMPTY [DEFINED - UNSET]" ||
		args[3] != "--m=MISSING [UNDEFINED - UNSET]" ||
		args[4] != "--lit=***\u009b\u202e&<>" {
		t.Errorf("hidden args = %#v", args)
	}
	envMap, _ := def["env"].(map[string]any)
	if envMap["P"] != "PRESENT [DEFINED - SET]" || envMap["E"] != "EMPTY [DEFINED - UNSET]" || envMap["M"] != "MISSING [UNDEFINED - UNSET]" {
		t.Errorf("hidden env = %#v", envMap)
	}
	remote := hidden.Entries[1]
	rdef := decodeShownDefinition(t, remote.DisplayDefinition)
	if rdef["url"] != "https://example.com/PRESENT [DEFINED - SET]/EMPTY [DEFINED - UNSET]/MISSING [UNDEFINED - UNSET]" {
		t.Errorf("hidden remote url = %v", rdef["url"])
	}
	headers, _ := rdef["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer PRESENT [DEFINED - SET]" || headers["X-M"] != "MISSING [UNDEFINED - UNSET]" {
		t.Errorf("hidden headers = %#v", headers)
	}

	// Named show includes translations and keeps references when hidden.
	named, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "local",
		MCP:       ops.MCPOptions{GOOS: "linux", EnvValue: envValue},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ShowMCP named: %v", err)
	}
	if len(named.Entries) != 1 || named.Entries[0].Name != "local" {
		t.Fatalf("named = %+v", named)
	}
	entry := named.Entries[0]
	if !json.Valid(entry.Claude) || !json.Valid(entry.OpenCode) {
		t.Errorf("hidden translations invalid JSON")
	}
	if !strings.Contains(string(entry.Claude), "${PRESENT}") || !strings.Contains(string(entry.OpenCode), "{env:PRESENT}") {
		t.Errorf("hidden translations lost references: %s / %s", entry.Claude, entry.OpenCode)
	}
	if strings.Contains(string(entry.Claude)+string(entry.OpenCode), "invented-ops-value-3606") ||
		strings.Contains(string(entry.Claude)+string(entry.OpenCode), "invented-literal-3606") {
		t.Errorf("hidden translations leaked a value")
	}

	// Reveal keeps values in the result only with Reveal and unmask translations.
	revealed, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "local", Reveal: true,
		MCP:       ops.MCPOptions{GOOS: "linux", EnvValue: envValue},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ShowMCP reveal: %v", err)
	}
	entry = revealed.Entries[0]
	vars = showVars(entry)
	if v := vars["PRESENT"]; v.Value != "invented-ops-value-3606" || v.State != "[DEFINED - SET]" {
		t.Errorf("revealed PRESENT = %+v", v)
	}
	if v := vars["EMPTY"]; v.Value != "" || v.State != "[DEFINED - UNSET]" {
		t.Errorf("revealed EMPTY = %+v", v)
	}
	if v := vars["MISSING"]; v.Value != "" || v.State != "[UNDEFINED - UNSET]" {
		t.Errorf("revealed MISSING = %+v", v)
	}
	def = decodeShownDefinition(t, entry.DisplayDefinition)
	args, _ = def["args"].([]any)
	if args[0] != "${TRAMA_LOOM}/x" || args[1] != "--p=invented-ops-value-3606" ||
		args[2] != "--e=EMPTY [DEFINED - UNSET]" || args[3] != "--m=MISSING [UNDEFINED - UNSET]" ||
		args[4] != "--lit=sk-invented-literal-3606-\u009b\u202e&<>" {
		t.Errorf("revealed args = %#v", args)
	}
	claudeText, openCodeText := string(entry.DisplayClaude), string(entry.DisplayOpenCode)
	if !json.Valid(entry.DisplayClaude) || !json.Valid(entry.DisplayOpenCode) {
		t.Errorf("revealed translations invalid JSON: %s / %s", entry.DisplayClaude, entry.DisplayOpenCode)
	}
	if !strings.Contains(claudeText, "${PRESENT}") || !strings.Contains(claudeText, "${EMPTY}") ||
		!strings.Contains(claudeText, "${MISSING}") ||
		!strings.Contains(openCodeText, "{env:PRESENT}") || !strings.Contains(openCodeText, "{env:EMPTY}") ||
		!strings.Contains(openCodeText, "{env:MISSING}") {
		t.Errorf("revealed translations lost references: %s / %s", claudeText, openCodeText)
	}
	for _, text := range []string{claudeText, openCodeText} {
		for _, forbidden := range []string{
			"invented-ops-value-3606",
			"[DEFINED - SET]", "[DEFINED - UNSET]", "[UNDEFINED - UNSET]",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("revealed translation contains %q: %s", forbidden, text)
			}
		}
		if !strings.Contains(text, "sk-invented-literal-3606-") {
			t.Errorf("revealed translation did not show literal secret: %s", text)
		}
		for _, escape := range []string{`\u009b`, `\u202e`} {
			if !strings.Contains(text, escape) {
				t.Errorf("revealed translation missing JSON escape %s: %s", escape, text)
			}
		}
		for _, raw := range []string{"\u009b", "\u202e"} {
			if strings.Contains(text, raw) {
				t.Errorf("revealed translation contains raw control/format character %q: %s", raw, text)
			}
		}
		if !strings.Contains(text, "&<>") || strings.Contains(text, `\u003c`) {
			t.Errorf("revealed translation escaped or lost &<>: %s", text)
		}
	}
}

func TestPln0036ShowMCPEnvPresenceFallbackSinglePassAndEscapes(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/presence.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--a=${A}", "--b=${B}"]
}`)
	// EnvValue nil and EnvPresent injected: presence only, empty value.
	present, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "presence", Reveal: true,
		MCP: ops.MCPOptions{GOOS: "linux", EnvPresent: func(name string) bool {
			return name == "A"
		}},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	vars := showVars(present.Entries[0])
	if v := vars["A"]; !v.Defined || v.Set || v.Value != "" || v.State != "[DEFINED - UNSET]" {
		t.Errorf("A with EnvPresent = %+v", v)
	}
	if v := vars["B"]; v.Defined || v.Set || v.Value != "" || v.State != "[UNDEFINED - UNSET]" {
		t.Errorf("B with EnvPresent = %+v", v)
	}
	def := decodeShownDefinition(t, present.Entries[0].DisplayDefinition)
	args, _ := def["args"].([]any)
	if len(args) != 2 || args[0] != "--a=A [DEFINED - UNSET]" || args[1] != "--b=B [UNDEFINED - UNSET]" {
		t.Errorf("presence args = %#v", args)
	}

	// Single pass: ${OTHER} inside a value is not expanded.
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/single.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--v=${NAME}"]
}`)
	single, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "single", Reveal: true,
		MCP: ops.MCPOptions{GOOS: "linux", EnvValue: func(name string) (string, bool) {
			switch name {
			case "NAME":
				return "prefix-${OTHER}-suffix", true
			case "OTHER":
				return "invented-expanded-3607", true
			}
			return "", false
		}},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	def = decodeShownDefinition(t, single.Entries[0].DisplayDefinition)
	args, _ = def["args"].([]any)
	if args[0] != "--v=prefix-${OTHER}-suffix" {
		t.Errorf("single pass arg = %v", args[0])
	}
	for _, raw := range [][]byte{single.Entries[0].DisplayDefinition, single.Entries[0].DisplayClaude, single.Entries[0].DisplayOpenCode} {
		if strings.Contains(string(raw), "invented-expanded-3607") {
			t.Errorf("single pass expanded OTHER: %s", raw)
		}
	}

	// Control and format characters are JSON escapes; &, < and > stay literal.
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/ctrl.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--v=${CTRL}", "--lit=sk-invented-literal-3608-\u009b\u202e&<>"]
}`)
	ctrlValue := "x\x1b\n\t\x7f\u009b\u202e&<>" + string([]byte{0xff}) + "y"
	ctrl, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "ctrl", Reveal: true,
		MCP: ops.MCPOptions{GOOS: "linux", EnvValue: func(name string) (string, bool) {
			if name == "CTRL" {
				return ctrlValue, true
			}
			return "", false
		}},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	entry := ctrl.Entries[0]
	defText := string(entry.DisplayDefinition)
	if !json.Valid(entry.DisplayDefinition) {
		t.Errorf("definition with control value is not valid JSON:\n%s", entry.DisplayDefinition)
	}
	for _, escape := range []string{`\u001b`, `\n`, `\t`, `\u007f`, `\u009b`, `\u202e`} {
		if !strings.Contains(defText, escape) {
			t.Errorf("definition missing JSON escape %s in %s", escape, defText)
		}
	}
	for _, r := range []string{"\x1b", "\x7f", "\u009b", "\u202e"} {
		if strings.Contains(defText, r) {
			t.Errorf("raw control/format character %q in definition %s", r, defText)
		}
	}
	if !strings.Contains(defText, "&<>") || strings.Contains(defText, `\u003c`) {
		t.Errorf("&<> was escaped or missing in definition %s", defText)
	}

	claudeText, openCodeText := string(entry.DisplayClaude), string(entry.DisplayOpenCode)
	if !strings.Contains(claudeText, "${CTRL}") || !strings.Contains(openCodeText, "{env:CTRL}") {
		t.Errorf("revealed translations lost references: %s / %s", claudeText, openCodeText)
	}
	for _, text := range []string{claudeText, openCodeText} {
		if !json.Valid([]byte(text)) {
			t.Errorf("translation is not valid JSON: %s", text)
		}
		for _, forbidden := range []string{
			ctrlValue, `x\u001b`, "[DEFINED - SET]", "[DEFINED - UNSET]", "[UNDEFINED - UNSET]",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("revealed translation contains %q: %s", forbidden, text)
			}
		}
		if !strings.Contains(text, "sk-invented-literal-3608-") {
			t.Errorf("revealed translation did not show literal secret: %s", text)
		}
		for _, escape := range []string{`\u009b`, `\u202e`} {
			if !strings.Contains(text, escape) {
				t.Errorf("missing JSON escape %s in translation %s", escape, text)
			}
		}
		for _, r := range []string{"\u009b", "\u202e"} {
			if strings.Contains(text, r) {
				t.Errorf("raw control/format character %q in translation %s", r, text)
			}
		}
		if !strings.Contains(text, "&<>") || strings.Contains(text, `\u003c`) {
			t.Errorf("&<> was escaped or missing in translation %s", text)
		}
	}
}

func TestPln0036ShowMCPListingFiltersAndInvalid(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	for _, layer := range []string{"alpha", "beta", "empty"} {
		write(t, filepath.Join(root, "loom"), "knowledge/"+layer+"/knowledge.json",
			`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/z-main.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/a-main.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/a"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/alpha/mcp/alpha-srv.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/beta/mcp/shared.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/shared"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/shared.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/shared"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad.json", `{"format":"cherenkov-1"`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad..json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	if err := os.MkdirAll(filepath.Join(root, "loom", "knowledge", "main", "mcp", "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte(`{"format":"cherenkov-1","type":"local","command":"outside-leak-ops"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(outside, filepath.Join(root, "loom", "knowledge", "main", "mcp", "link.json")) == nil

	all, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	var layers []string
	for _, entry := range all.Entries {
		if len(layers) == 0 || layers[len(layers)-1] != entry.Layer {
			layers = append(layers, entry.Layer)
		}
		if len(entry.Claude) != 0 || len(entry.OpenCode) != 0 {
			t.Errorf("show all included translations for %s", entry.Name)
		}
		if strings.Contains(string(entry.DefinitionBytes)+string(entry.DisplayDefinition)+entry.Reason, "outside-leak-ops") {
			t.Errorf("show followed link target: %+v", entry)
		}
	}
	wantLayers := []string{"main", "alpha", "beta"}
	if len(layers) != len(wantLayers) {
		t.Fatalf("layers = %v, want %v", layers, wantLayers)
	}
	for i := range wantLayers {
		if layers[i] != wantLayers[i] {
			t.Errorf("layers = %v, want %v", layers, wantLayers)
		}
	}
	// main order: a-main, bad, bad., folder, link (if linked), shared, z-main
	mainNames := []string{}
	for _, entry := range all.Entries {
		if entry.Layer == "main" {
			mainNames = append(mainNames, entry.Name)
		}
	}
	wantMain := []string{"a-main", "bad", "bad.", "folder"}
	if linked {
		wantMain = append(wantMain, "link")
	}
	wantMain = append(wantMain, "shared", "z-main")
	if strings.Join(mainNames, ",") != strings.Join(wantMain, ",") {
		t.Errorf("main names = %v, want %v", mainNames, wantMain)
	}
	for _, entry := range all.Entries {
		if entry.Name == "bad" || entry.Name == "bad." || entry.Name == "folder" || entry.Name == "link" {
			if entry.Valid || entry.Reason == "" {
				t.Errorf("invalid entry = %+v", entry)
			}
		}
	}

	// Layer filter and named filter.
	mainOnly, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Layer: "main", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range mainOnly.Entries {
		if entry.Layer != "main" {
			t.Errorf("layer filter included %s", entry.Layer)
		}
	}
	shared, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "shared", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(shared.Entries) != 2 || shared.Entries[0].Layer != "main" || shared.Entries[1].Layer != "beta" {
		t.Errorf("shared entries = %+v", shared.Entries)
	}
	filtered, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "shared", Layer: "beta", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Entries) != 1 || filtered.Entries[0].Layer != "beta" {
		t.Errorf("filtered shared = %+v", filtered.Entries)
	}
	if _, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "shared", Layer: "alpha", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	}); !failure.Is(err, failure.CodeMCPUnknown) {
		t.Errorf("name not in layer = %v, want E_MCP_UNKNOWN", err)
	}
	_, unknownErr := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Layer: "nope", URLPolicy: allowFile,
	})
	var unknownFailure *failure.Error
	if !errors.As(unknownErr, &unknownFailure) ||
		unknownFailure.Code != failure.CodeKnowledgeUnknown ||
		unknownFailure.Key != "error.knowledge.missing" ||
		unknownFailure.Params["knowledge"] != "nope" {
		t.Errorf("unknown layer = %#v, want E_KNOWLEDGE_UNKNOWN with mcp :show key", unknownErr)
	} else if _, hasRepo := unknownFailure.Params["repo"]; hasRepo {
		t.Errorf("unknown layer carries a repo param: %#v", unknownFailure.Params)
	}
	empty, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Layer: "empty", URLPolicy: allowFile,
	})
	if err != nil || len(empty.Entries) != 0 {
		t.Errorf("empty layer = %+v, %v", empty, err)
	}
	if _, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "missing", URLPolicy: allowFile,
	}); !failure.Is(err, failure.CodeMCPUnknown) {
		t.Errorf("missing name = %v, want E_MCP_UNKNOWN", err)
	}

	// Empty loom without name returns no entries and no error.
	root2 := newProject(t, r, loomURL)
	emptyLoom, err := ops.ShowMCP(ops.MCPShowOptions{Root: root2, URLPolicy: allowFile})
	if err != nil || len(emptyLoom.Entries) != 0 || emptyLoom.Name != "" {
		t.Errorf("empty loom = %+v, %v", emptyLoom, err)
	}
}

func TestMCPAddAndRemoveUnknownLayerKey(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"add", func() error {
			_, err := ops.AddMCP(ops.MCPAddOptions{
				Root: root, Layer: "nope", Stdin: strings.NewReader(""), URLPolicy: allowFile,
			})
			return err
		}},
		{"remove", func() error {
			_, err := ops.RemoveMCP(ops.MCPRemoveOptions{
				Root: root, Layer: "nope", HasLayer: true, Name: "db", URLPolicy: allowFile,
			})
			return err
		}},
	} {
		err := tc.call()
		var ferr *failure.Error
		if !errors.As(err, &ferr) ||
			ferr.Code != failure.CodeKnowledgeUnknown ||
			ferr.Key != "error.knowledge.missing" ||
			ferr.Params["knowledge"] != "nope" {
			t.Errorf("%s unknown layer = %#v, want E_KNOWLEDGE_UNKNOWN with error.knowledge.missing", tc.name, err)
			continue
		}
		if _, hasRepo := ferr.Params["repo"]; hasRepo {
			t.Errorf("%s unknown layer carries a repo param: %#v", tc.name, ferr.Params)
		}
	}
}
