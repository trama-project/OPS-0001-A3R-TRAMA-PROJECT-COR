package ops_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func addOpts(root, input string, present func(string) bool) ops.MCPAddOptions {
	return ops.MCPAddOptions{
		Root:      root,
		Stdin:     strings.NewReader(input),
		MCP:       ops.MCPOptions{GOOS: "linux", EnvPresent: present},
		URLPolicy: allowFile,
	}
}

func requireOpsCode(t *testing.T, err error, code string) *failure.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error = %T (%v), want *failure.Error %s", err, err, code)
	}
	if ferr.Code != code {
		t.Fatalf("code = %s, want %s (%v)", ferr.Code, code, ferr)
	}
	return ferr
}

func TestAddMCPWritesCanonicalWithVariables(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	statePath := filepath.Join(root, ".trama", "state.json")
	stateBefore, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	input := `{
  "mcpServers": {
    "db": {
      "command": "npx",
      "args": ["-y", "server", "--host=${DB_HOST:-localhost}", "--token=${DB_PASS:-secretpass}"],
      "env": {"DB_NAME": "app", "DB_PASSWORD": "${DB_PASSWORD:-hidden}"},
      "timeout": 30
    }
  }
}`
	result, err := ops.AddMCP(addOpts(root, input, func(name string) bool { return name == "DB_NAME" }))
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	if result.Form != "mcpServers" || len(result.Servers) != 1 {
		t.Fatalf("result = %+v", result)
	}
	server := result.Servers[0]
	if server.Name != "db" || server.Type != "local" || server.Path != "loom/knowledge/main/mcp/db.json" {
		t.Errorf("server = %+v", server)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	def, err := mcp.Parse(data)
	if err != nil {
		t.Fatalf("written file invalid: %v\n%s", err, data)
	}
	if def.Env["DB_NAME"] != "${DB_NAME}" || def.Env["DB_PASSWORD"] != "${DB_PASSWORD}" {
		t.Errorf("env = %+v", def.Env)
	}
	if strings.Contains(string(data), "secretpass") || strings.Contains(string(data), "hidden") || strings.Contains(string(data), "localhost") || strings.Contains(string(data), `"app"`) {
		t.Errorf("written file stored a literal: %s", data)
	}
	if string(def.Claude["timeout"]) != "30" {
		t.Errorf("claude timeout = %s", def.Claude["timeout"])
	}
	varBy := map[string]ops.MCPAddVariable{}
	for _, item := range result.Variables {
		varBy[item.Name] = item
	}
	if v := varBy["DB_NAME"]; !v.Defined || v.SetCommand != "" {
		t.Errorf("DB_NAME = %+v", v)
	}
	if v := varBy["DB_PASS"]; v.Defined || v.Suggested != "" || !strings.Contains(v.SetCommand, "read -rsp 'DB_PASS: ' v") {
		t.Errorf("DB_PASS = %+v", v)
	}
	if v := varBy["DB_HOST"]; v.Suggested != "localhost" {
		t.Errorf("DB_HOST suggestion = %+v", v)
	}
	if result.NextCommand != "trama agent :add <agent>" {
		t.Errorf("next = %q", result.NextCommand)
	}
	stateAfter, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(stateBefore) != string(stateAfter) {
		t.Error("AddMCP touched state.json")
	}
}

func TestAddMCPConvertsLiteralFlagAndAssignmentCases(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const literal = "invented-literal-4821"
	cases := []struct {
		name string
		args string
		gone string
	}{
		{"separate sensitive flag", `["--api-key","` + literal + `"]`, literal},
		{"equals sensitive flag", `["--token=` + literal + `"]`, literal},
		{"header flag bearer", `["-H","Authorization: Bearer ` + literal + `"]`, literal},
		{"environment assignment", `["API_KEY=` + literal + `"]`, literal},
		{"sensitive key path", `["--key","/path/k.pem"]`, "/path/k.pem"},
	}
	var input strings.Builder
	input.WriteString(`{"mcpServers":{`)
	for i, tc := range cases {
		if i > 0 {
			input.WriteString(",")
		}
		fmt.Fprintf(&input, `"s%d":{"command":"npx","args":%s}`, i, tc.args)
	}
	input.WriteString(`}}`)
	result, err := ops.AddMCP(addOpts(root, input.String(), func(string) bool { return false }))
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	if len(result.Servers) != len(cases) {
		t.Fatalf("servers = %+v", result.Servers)
	}
	output := fmt.Sprintf("%+v", result)
	for i, tc := range cases {
		path := filepath.Join(root, "loom", "knowledge", "main", "mcp", fmt.Sprintf("s%d.json", i))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if strings.Contains(string(data), tc.gone) {
			t.Errorf("%s: written file kept literal %q: %s", tc.name, tc.gone, data)
		}
		if strings.Contains(string(result.Servers[i].Definition), tc.gone) {
			t.Errorf("%s: result definition kept literal %q: %s", tc.name, tc.gone, result.Servers[i].Definition)
		}
		if strings.Contains(output, tc.gone) {
			t.Errorf("%s: result output kept literal %q: %s", tc.name, tc.gone, output)
		}
	}
}

func TestAddMCPExistingCaseAndDamaged(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	target := filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json")
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json", "{ broken")
	before, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ops.AddMCP(addOpts(root, `{"mcpServers":{"db":{"command":"npx"}}}`, nil))
	requireOpsCode(t, err, failure.CodeMCPExists)
	after, _ := os.ReadFile(target)
	if string(before) != string(after) {
		t.Error("existing damaged file was modified")
	}
	// Different case in the file name.
	upper := filepath.Join(root, "loom", "knowledge", "main", "mcp", "Other.json")
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/Other.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	beforeUpper, _ := os.ReadFile(upper)
	_, err = ops.AddMCP(addOpts(root, `{"mcpServers":{"other":{"command":"npx"}}}`, nil))
	requireOpsCode(t, err, failure.CodeMCPExists)
	afterUpper, _ := os.ReadFile(upper)
	if string(beforeUpper) != string(afterUpper) {
		t.Error("case-different existing file was modified")
	}
	// Multi server: all or none.
	_, err = ops.AddMCP(addOpts(root, `{"mcpServers":{"good":{"command":"npx"},"db":{"command":"npx"}}}`, nil))
	requireOpsCode(t, err, failure.CodeMCPExists)
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "good.json")); !os.IsNotExist(err) {
		t.Error("partial write happened when the second server existed")
	}
}

func TestAddMCPDryRunAndLayerAndLinks(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	opts := addOpts(root, `{"mcpServers":{"db":{"command":"npx","env":{"DB_NAME":"app"}}}}`, nil)
	opts.DryRun = true
	result, err := ops.AddMCP(opts)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !result.DryRun || len(result.Servers) != 1 || len(result.Servers[0].Definition) == 0 {
		t.Errorf("result = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json")); !os.IsNotExist(err) {
		t.Error("dry run wrote the file")
	}
	// Unknown layer.
	bad := addOpts(root, `{"mcpServers":{"db":{"command":"npx"}}}`, nil)
	bad.Layer = "missing"
	_, err = ops.AddMCP(bad)
	requireOpsCode(t, err, failure.CodeKnowledgeUnknown)
	// Non-main layer.
	if err := os.MkdirAll(filepath.Join(root, "loom", "knowledge", "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	if err := os.MkdirAll(filepath.Join(root, "loom", "knowledge", "backend", "mcp"), 0o755); err != nil {
		t.Fatal(err)
	}
	layerOpts := addOpts(root, `{"mcpServers":{"db":{"command":"npx"}}}`, nil)
	layerOpts.Layer = "backend"
	if _, err := ops.AddMCP(layerOpts); err != nil {
		t.Fatalf("layer add: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend", "mcp", "db.json")); err != nil {
		t.Error("layer file missing")
	}
	// Same name in another layer is allowed and reported.
	mainOpts := addOpts(root, `{"mcpServers":{"db":{"url":"https://example.com/mcp"}}}`, nil)
	mainResult, err := ops.AddMCP(mainOpts)
	if err != nil {
		t.Fatalf("main add: %v", err)
	}
	if len(mainResult.Servers[0].OtherLayers) != 1 || mainResult.Servers[0].OtherLayers[0] != "backend" {
		t.Errorf("other layers = %+v", mainResult.Servers[0].OtherLayers)
	}
	// Symlink in mcp/ is refused.
	otherRoot := newProject(t, r, loomURL)
	mcpFolder := filepath.Join(otherRoot, "loom", "knowledge", "main", "mcp")
	realDir := filepath.Join(otherRoot, "real-mcp")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(mcpFolder); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, mcpFolder); err == nil {
		_, err := ops.AddMCP(addOpts(otherRoot, `{"mcpServers":{"x":{"command":"npx"}}}`, nil))
		requireOpsCode(t, err, failure.CodeGuardPath)
	}
}

func TestAddMCPWindowsCommandAndClaudeWarning(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	opts := addOpts(root, `{"mcpServers":{"remote":{"url":"https://example.com/mcp?key=${ANTHROPIC_API_KEY}"}}}`, func(string) bool { return false })
	opts.MCP.GOOS = "windows"
	result, err := ops.AddMCP(opts)
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	foundWarn := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPVarClaudeEmpty && warning.Params["name"] == "remote" && warning.Params["var"] == "ANTHROPIC_API_KEY" {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Errorf("warnings = %+v", result.Warnings)
	}
	for _, item := range result.Variables {
		if item.Name == "ANTHROPIC_API_KEY" {
			if !strings.Contains(item.SetCommand, "$v = (New-Object System.Net.NetworkCredential('', (Read-Host 'ANTHROPIC_API_KEY' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('ANTHROPIC_API_KEY', $v, 'User'); $env:ANTHROPIC_API_KEY = $v; Remove-Variable v") {
				t.Errorf("windows command = %q", item.SetCommand)
			}
			if strings.Contains(item.SetCommand, "&&") {
				t.Error("windows command uses &&")
			}
		}
	}
}

func TestShowMCPMasksSecretsAndReportsInvalid(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const secret = "sk-" + "showsecret123456"
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--token", "-`+secret+`", "--x=${VAR}"],
  "env": {"DB_NAME": "${DB_NAME}"}
}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad.json", `{"format":"cherenkov-1","type":"local","command":"npx","args":["`+secret+`"`)
	result, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: "srv",
		MCP:       ops.MCPOptions{GOOS: "linux", EnvPresent: func(name string) bool { return name == "DB_NAME" }},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ShowMCP: %v", err)
	}
	if len(result.Entries) != 1 || !result.Entries[0].Valid {
		t.Fatalf("entries = %+v", result.Entries)
	}
	entry := result.Entries[0]
	if strings.Contains(string(entry.DefinitionBytes), secret) {
		t.Errorf("show leaked secret:\n%s", entry.DefinitionBytes)
	}
	if len(entry.Variables) != 2 || !entry.Variables[0].Defined || entry.Variables[1].Defined {
		// Variables are sorted: DB_NAME, VAR.
		t.Errorf("variables = %+v", entry.Variables)
	}
	if len(entry.Claude) == 0 || len(entry.OpenCode) == 0 {
		t.Error("translations missing")
	}
	if strings.Contains(string(entry.Claude)+string(entry.OpenCode), secret) {
		t.Error("translation leaked secret")
	}
	// Damaged file: reason only, no content.
	bad, err := ops.ShowMCP(ops.MCPShowOptions{Root: root, Name: "bad", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("ShowMCP bad: %v", err)
	}
	if len(bad.Entries) != 1 || bad.Entries[0].Valid || bad.Entries[0].Reason == "" {
		t.Errorf("bad = %+v", bad.Entries)
	}
	if strings.Contains(bad.Entries[0].Reason, secret) {
		t.Error("invalid reason leaked content")
	}
	_, err = ops.ShowMCP(ops.MCPShowOptions{Root: root, Name: "missing", URLPolicy: allowFile})
	requireOpsCode(t, err, failure.CodeMCPUnknown)
}

func TestRemoveMCPConfirmationAndSafety(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	target := filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json")
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	// No confirm callback: refused like knowledge :remove.
	_, err := ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "db", URLPolicy: allowFile})
	requireOpsCode(t, err, failure.CodeCLIInvalidValue)
	// Cancelled keeps the file.
	result, err := ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "db", Confirm: func(path string) (bool, error) {
		if !strings.HasSuffix(path, "knowledge/main/mcp/db.json") {
			t.Errorf("confirm path = %q", path)
		}
		return false, nil
	}, URLPolicy: allowFile})
	if err != nil || !result.Cancelled || result.Removed {
		t.Fatalf("cancel = %+v, %v", result, err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error("cancelled removal deleted the file")
	}
	stateBefore, _ := os.ReadFile(filepath.Join(root, ".trama", "state.json"))
	result, err = ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "db", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile})
	if err != nil || !result.Removed {
		t.Fatalf("remove = %+v, %v", result, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("file still exists after removal")
	}
	stateAfter, _ := os.ReadFile(filepath.Join(root, ".trama", "state.json"))
	if string(stateBefore) != string(stateAfter) {
		t.Error("RemoveMCP touched state.json")
	}
	// Missing.
	_, err = ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "db", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile})
	requireOpsCode(t, err, failure.CodeMCPUnknown)

	// Damaged file can be removed.
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/broken.json", "{ broken")
	if _, err := ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "broken", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile}); err != nil {
		t.Errorf("remove damaged: %v", err)
	}
	// Symlink refused and its target survives.
	outside := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "loom", "knowledge", "main", "mcp", "link.json")
	if err := os.Symlink(outside, link); err == nil {
		_, err := ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "link", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile})
		requireOpsCode(t, err, failure.CodeMCPNotRegular)
		if data, _ := os.ReadFile(outside); string(data) != "keep" {
			t.Error("link target was touched")
		}
	}
	// Folder refused.
	if err := os.MkdirAll(filepath.Join(root, "loom", "knowledge", "main", "mcp", "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "folder", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile})
	requireOpsCode(t, err, failure.CodeMCPNotRegular)

	// Ambiguous name across layers.
	if err := os.MkdirAll(filepath.Join(root, "loom", "knowledge", "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	write(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/dup.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/dup.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	_, err = ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "dup", Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile})
	requireOpsCode(t, err, failure.CodeMCPAmbiguous)
	if _, err := ops.RemoveMCP(ops.MCPRemoveOptions{Root: root, Name: "dup", Layer: "backend", HasLayer: true, Confirm: func(string) (bool, error) { return true, nil }, URLPolicy: allowFile}); err != nil {
		t.Fatalf("remove with layer: %v", err)
	}
}

func TestShowMCPMasksReferenceQueryAndFragmentSecrets(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const secret = "invented-show-query-7742"
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "${BASE}/mcp?page=2&token=`+secret+`#frag?key=`+secret+`"
}`)
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/local.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--url=${B}/x?a=1&key=`+secret+`", "${B}/y?token=`+secret+`"]
}`)
	for _, name := range []string{"remote", "local"} {
		t.Run(name, func(t *testing.T) {
			result, err := ops.ShowMCP(ops.MCPShowOptions{
				Root: root, Name: name,
				MCP:       ops.MCPOptions{GOOS: "linux"},
				URLPolicy: allowFile,
			})
			if err != nil {
				t.Fatalf("ShowMCP: %v", err)
			}
			if len(result.Entries) != 1 || !result.Entries[0].Valid {
				t.Fatalf("entries = %+v", result.Entries)
			}
			entry := result.Entries[0]
			for label, value := range map[string]string{
				"definition": string(entry.DefinitionBytes),
				"claude":     string(entry.Claude),
				"opencode":   string(entry.OpenCode),
				"url":        entry.Definition.URL,
				"args":       strings.Join(entry.Definition.Args, " "),
			} {
				if strings.Contains(value, secret) {
					t.Errorf("%s leaked secret: %s", label, value)
				}
			}
			if !strings.Contains(string(entry.DefinitionBytes), "***") {
				t.Errorf("definition has no ***: %s", entry.DefinitionBytes)
			}
		})
	}
}

func TestSafeMCPParamMasksTokenShapedNames(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	token := "ghp_" + "inventedtoken654321"
	_, err := ops.ShowMCP(ops.MCPShowOptions{Root: root, Name: token, URLPolicy: allowFile})
	ferr := requireOpsCode(t, err, failure.CodeMCPUnknown)
	if ferr.Params["name"] != "?" {
		t.Errorf("name param = %q, want ?", ferr.Params["name"])
	}
	for _, value := range ferr.Params {
		if strings.Contains(value, token) {
			t.Errorf("error echoed token: %+v", ferr.Params)
		}
	}
}

func TestAddMCPServerJSONConversionAndOmittedOptionals(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	input := `{
  "name": "io.example/demo",
  "packages": [{
    "registryType": "npm",
    "identifier": "@scope/demo",
    "version": "1.0.0",
    "transport": {"type": "stdio"},
    "environmentVariables": [
      {"name": "DEMO_TOKEN", "isRequired": true, "isSecret": true},
      {"name": "DEMO_COLOR", "default": "blue", "choices": ["blue", "red"]}
    ],
    "packageArguments": [
      {"type": "positional", "valueHint": "dir", "isRequired": true, "isRepeated": true}
    ]
  }]
}`
	opts := addOpts(root, input, func(string) bool { return false })
	result, err := ops.AddMCP(opts)
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	if result.Form != "server.json (2025-12-11)" || result.SchemaVersion != "2025-12-11" || !result.SchemaAssumed {
		t.Errorf("form/schema = %q %q %v", result.Form, result.SchemaVersion, result.SchemaAssumed)
	}
	if len(result.Servers) != 1 {
		t.Fatalf("servers = %+v", result.Servers)
	}
	server := result.Servers[0]
	if server.Name != "demo" || !server.NameDerived || server.ChosenOption != "npm @scope/demo@1.0.0" {
		t.Errorf("server = %+v", server)
	}
	if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "DEMO_COLOR" ||
		len(server.OmittedOptionals[0].Choices) != 2 || len(server.RepeatedArgs) != 1 || server.RepeatedArgs[0] != "dir" {
		t.Errorf("omitted/repeated = %+v / %v", server.OmittedOptionals, server.RepeatedArgs)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	def, err := mcp.Parse(data)
	if err != nil {
		t.Fatalf("written definition invalid: %v\n%s", err, data)
	}
	if def.Args[2] != "${DEMO_DIR}" || def.Env["DEMO_TOKEN"] != "${DEMO_TOKEN}" || len(def.Env) != 1 {
		t.Errorf("def = %+v", def)
	}
	vars := map[string]ops.MCPAddVariable{}
	for _, item := range result.Variables {
		vars[item.Name] = item
	}
	if !vars["DEMO_TOKEN"].Secret || vars["DEMO_TOKEN"].Suggested != "" {
		t.Errorf("token var = %+v", vars["DEMO_TOKEN"])
	}
	if _, ok := vars["DEMO_COLOR"]; ok {
		t.Errorf("omitted optional still reported as variable: %+v", vars["DEMO_COLOR"])
	}
	if v := vars["DEMO_DIR"]; !v.Defined && v.SetCommand == "" {
		t.Errorf("dir var = %+v", v)
	}
}

func TestAddMCPServerJSONInteractiveChoicesAndOptionals(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	input := `{
  "name": "io.example/hybrid",
  "packages": [{
    "registryType": "npm", "identifier": "pkg", "version": "1.0.0", "transport": {"type": "stdio"},
    "environmentVariables": [{"name": "PUBLIC", "default": "d"}]
  }],
  "remotes": [{"type": "streamable-http", "url": "https://api.example.com/mcp"}]
}`
	opts := addOpts(root, input, func(string) bool { return false })
	opts.Interactive = true
	asked := []string{}
	opts.ChooseServerOption = func(choices []mcp.ServerJSONChoice) (int, error) {
		if len(choices) != 2 {
			t.Errorf("choices = %+v", choices)
		}
		return 0, nil
	}
	opts.AskOptional = func(q mcp.OptionalQuestion) (bool, error) {
		asked = append(asked, q.Name)
		return true, nil
	}
	result, err := ops.AddMCP(opts)
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	if len(asked) != 1 || asked[0] != "PUBLIC" {
		t.Errorf("asked = %v", asked)
	}
	server := result.Servers[0]
	if server.Name != "hybrid" || strings.Join(server.OmittedOptions, ",") != "streamable-http" {
		t.Errorf("server = %+v", server)
	}
	if len(server.OmittedOptionals) != 0 {
		t.Errorf("omitted = %+v", server.OmittedOptionals)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "hybrid.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"PUBLIC": "${PUBLIC}"`) {
		t.Errorf("included optional missing:\n%s", data)
	}
	// Without terminal, several usable options are an error and never chosen silently.
	root2 := newProject(t, r, loomURL)
	_, err = ops.AddMCP(addOpts(root2, input, nil))
	ferr := requireOpsCode(t, err, failure.CodeMCPOption)
	if ferr.Key != "error.mcp.serverjson.multiple" || !strings.Contains(ferr.Params["options"], "npm pkg@1.0.0") {
		t.Errorf("multiple err = %v %+v", ferr.Key, ferr.Params)
	}
	if _, statErr := os.Stat(filepath.Join(root2, "loom", "knowledge", "main", "mcp", "hybrid.json")); !os.IsNotExist(statErr) {
		t.Error("multiple options wrote a server")
	}
	// Dry run asks the same questions and writes nothing.
	root3 := newProject(t, r, loomURL)
	dry := addOpts(root3, input, nil)
	dry.DryRun = true
	dry.Interactive = true
	dry.ChooseServerOption = func([]mcp.ServerJSONChoice) (int, error) { return 1, nil }
	asked = nil
	dry.AskOptional = func(q mcp.OptionalQuestion) (bool, error) { asked = append(asked, q.Name); return false, nil }
	if _, err := ops.AddMCP(dry); err != nil {
		t.Fatalf("dry: %v", err)
	}
	if len(asked) != 0 {
		t.Errorf("dry asked unexpected: %v", asked)
	}
	if _, err := os.Stat(filepath.Join(root3, "loom", "knowledge", "main", "mcp", "hybrid.json")); !os.IsNotExist(err) {
		t.Error("dry run wrote a file")
	}
}

func TestAddMCPServerJSONSecretsNeverReachFilesOrOutput(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const secret = "inventedvalue7731"
	const token = "sk-" + "inventedtoken7731"
	input := `{
  "name": "io.example/safe",
  "packages": [{
    "registryType": "npm", "identifier": "pkg", "version": "1.0.0", "transport": {"type": "stdio"},
    "environmentVariables": [
      {"name": "API_KEY", "value": "` + secret + `"},
      {"name": "PLAIN", "default": "` + token + `", "isRequired": true},
      {"name": "OPTIONAL_SECRET", "default": "` + secret + `", "isSecret": true}
    ]
  }]
}`
	for _, dry := range []bool{true, false} {
		opts := addOpts(root, input, func(string) bool { return false })
		opts.DryRun = dry
		result, err := ops.AddMCP(opts)
		if err != nil {
			t.Fatalf("dry=%v AddMCP: %v", dry, err)
		}
		text := fmt.Sprintf("%+v", result)
		for _, needle := range []string{secret, token} {
			if strings.Contains(text, needle) {
				t.Errorf("dry=%v result leaked %q: %s", dry, needle, text)
			}
			for _, server := range result.Servers {
				if strings.Contains(string(server.Definition), needle) {
					t.Errorf("dry=%v definition leaked %q", dry, needle)
				}
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "safe.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) || strings.Contains(string(data), token) {
		t.Errorf("written file leaked secret:\n%s", data)
	}
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || strings.Contains(path, ".git") {
			return walkErr
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(body), secret) || strings.Contains(string(body), token) {
			t.Errorf("%s leaked a secret", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestP26AddMCPRejectsLiteralAndKeepsReference(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const literal = "invented literal secret 4412"
	input := `{"mcpServers":{"srv":{"command":"sh","args":["API_KEY=` + literal + ` orden"]}}}`
	_, err := ops.AddMCP(addOpts(root, input, nil))
	ferr := requireOpsCode(t, err, failure.CodeMCPSecret)
	if ferr.Key != "error.mcp.secret.assignment" || ferr.Params["reference"] != "${API_KEY}" {
		t.Errorf("err = %s %+v", ferr.Key, ferr.Params)
	}
	for _, value := range ferr.Params {
		if strings.Contains(value, literal) {
			t.Errorf("error leaked value: %+v", ferr.Params)
		}
	}
	if _, statErr := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json")); !os.IsNotExist(statErr) {
		t.Error("rejected input wrote a file")
	}
	kept := `{"mcpServers":{"srv":{"command":"sh","args":["API_KEY=${API_KEY} server"]}}}`
	if _, err := ops.AddMCP(addOpts(root, kept, nil)); err != nil {
		t.Fatalf("reference kept: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json"))
	if err != nil {
		t.Fatal(err)
	}
	def, err := mcp.Parse(data)
	if err != nil {
		t.Fatalf("written definition invalid: %v\n%s", err, data)
	}
	if len(def.Args) != 1 || def.Args[0] != "API_KEY=${API_KEY} server" {
		t.Errorf("args = %v", def.Args)
	}
}
