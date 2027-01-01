package ops_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func writeMCP(t *testing.T, root, name, body string) {
	t.Helper()
	write(t, filepath.Join(root, "loom"), filepath.Join("knowledge", "main", "mcp", name+".json"), body)
}

func TestMCPLocalTrustedMaterializesBothAgents(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{
  "format": 2,
  "type": "local",
  "command": "npx",
  "args": ["-y", "server"],
  "env": {"DB_HOST": "${DB_HOST}"}
}`)

	asked := 0
	confirm := func(request mcp.TrustRequest) (bool, error) {
		asked++
		if request.Name != "db" || request.Command != "npx" {
			t.Errorf("request = %+v", request)
		}
		return true, nil
	}
	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux", Confirm: confirm, EnvPresent: func(string) bool { return true }}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if asked != 1 {
		t.Fatalf("asked = %d", asked)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %+v", result.Warnings)
	}
	claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
	data, err := os.ReadFile(claudeFile)
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	var claude struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &claude); err != nil {
		t.Fatalf("claude json: %v", err)
	}
	if claude.MCPServers["db"].Command != "npx" || claude.MCPServers["db"].Env["DB_HOST"] != "${DB_HOST}" {
		t.Errorf("claude entry = %+v", claude.MCPServers["db"])
	}

	noAsk := func(mcp.TrustRequest) (bool, error) {
		t.Error("an already trusted server asked again")
		return false, nil
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", MCP: ops.MCPOptions{GOOS: "linux", Confirm: noAsk}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	openData, err := os.ReadFile(filepath.Join(root, "repos", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("opencode.json: %v", err)
	}
	var open map[string]json.RawMessage
	if err := json.Unmarshal(openData, &open); err != nil {
		t.Fatalf("opencode json: %v", err)
	}
	var section struct {
		Servers map[string]struct {
			Command     []string          `json:"command"`
			Environment map[string]string `json:"environment"`
		} `json:"servers"`
	}
	if err := json.Unmarshal(open["mcp"], &section); err != nil {
		t.Fatalf("mcp section: %v", err)
	}
	if got := section.Servers["db"].Command; len(got) != 3 || got[0] != "npx" {
		t.Errorf("opencode command = %v", got)
	}
	if section.Servers["db"].Environment["DB_HOST"] != "{env:DB_HOST}" {
		t.Errorf("opencode env = %v", section.Servers["db"].Environment)
	}
}

func TestMCPUntrustedIsSkipped(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":2,"type":"local","command":"npx"}`)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Fatal(".mcp.json was materialized without trust")
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPUntrusted {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestMCPOSFilterSelectsMaterialization(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "win", `{"format":2,"type":"remote","url":"https://win.example.com/mcp","os":["windows"]}`)
	writeMCP(t, root, "lin", `{"format":2,"type":"remote","url":"https://lin.example.com/mcp","os":["linux"]}`)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if !strings.Contains(string(data), `"lin"`) || strings.Contains(string(data), `"win"`) {
		t.Errorf(".mcp.json = %s", data)
	}

	statuses, _, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatalf("ListMCP: %v", err)
	}
	oses := map[string][]string{}
	for _, status := range statuses {
		oses[status.Name] = status.OS
	}
	if len(oses["win"]) != 1 || oses["win"][0] != "windows" || len(oses["lin"]) != 1 || oses["lin"][0] != "linux" {
		t.Errorf("os column = %+v", oses)
	}
}

func TestMCPUnknownOSIsInvalid(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "bad", `{"format":2,"type":"remote","url":"https://x/mcp","os":["plan9"]}`)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "bad" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestMCPLoomTokenIsResolved(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "tool", `{
  "format": 2,
  "type": "local",
  "command": "${TRAMA_LOOM}/bin/tool",
  "args": ["--root", "${TRAMA_LOOM}"]
}`)
	loomDir := filepath.Join(root, "loom")
	var asked mcp.TrustRequest
	confirm := func(request mcp.TrustRequest) (bool, error) {
		asked = request
		return true, nil
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux", Confirm: confirm}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if asked.Command != loomDir+"/bin/tool" {
		t.Errorf("trust command = %q", asked.Command)
	}
	if len(asked.Args) != 2 || asked.Args[1] != loomDir {
		t.Errorf("trust args = %v", asked.Args)
	}

	var claude struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if err := json.Unmarshal(data, &claude); err != nil {
		t.Fatalf("json: %v", err)
	}
	entry := claude.MCPServers["tool"]
	if entry.Command != loomDir+"/bin/tool" || len(entry.Args) != 2 || entry.Args[1] != loomDir {
		t.Errorf("claude entry = %+v", entry)
	}
	if strings.Contains(string(data), "TRAMA_LOOM") {
		t.Errorf("unresolved token in .mcp.json: %s", data)
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	open, err := os.ReadFile(filepath.Join(root, "repos", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("opencode.json: %v", err)
	}
	if strings.Contains(string(open), "TRAMA_LOOM") || strings.Contains(string(open), "{env:TRAMA_LOOM}") {
		t.Errorf("unresolved token in opencode.json: %s", open)
	}
	if !strings.Contains(string(open), strings.ReplaceAll(loomDir, `\`, `\\`)) {
		t.Errorf("resolved loom path missing: %s", open)
	}
}

func TestDoctorMCPVarCharsKeepsValueOut(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	writeMCP(t, root, "remote", `{
  "format": 2,
  "type": "remote",
  "url": "https://example.com/mcp",
  "headers": {"Authorization": "${TOKEN}"}
}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	secret := "p@$${x}%"
	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root:       root,
		URLPolicy:  allowFile,
		EnvPresent: func(string) bool { return true },
		EnvValue:   func(string) (string, bool) { return secret, true },
		GOOS:       "linux",
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == ops.WMCPVarChars && finding.Params["name"] == "remote" && finding.Params["var"] == "TOKEN" {
			found = true
		}
		for _, value := range finding.Params {
			if strings.Contains(value, secret) {
				t.Fatalf("a finding leaked the value: %+v", finding)
			}
		}
	}
	if !found {
		t.Errorf("findings = %+v, want W_MCP_VAR_CHARS", report.Findings)
	}
}

func TestMCPDisableAndEnable(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "remote", `{"format":2,"type":"remote","url":"https://example.com/mcp"}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
	if _, err := os.Stat(claudeFile); err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "remote", Enable: false, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(claudeFile); !os.IsNotExist(err) {
		t.Fatal(".mcp.json was not removed on disable")
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "remote", Enable: true, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if _, err := os.Stat(claudeFile); err != nil {
		t.Fatalf(".mcp.json was not restored: %v", err)
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "nope", Enable: true, URLPolicy: allowFile,
	}); !failure.Is(err, failure.CodeMCPUnknown) {
		t.Fatalf("unknown server error = %v", err)
	}
}

func TestMCPListShowsLayer(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	writeMCP(t, root, "db", `{"format":2,"type":"remote","url":"https://example.com/mcp"}`)

	statuses, warnings, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatalf("ListMCP: %v", err)
	}
	if len(statuses) != 1 || statuses[0].Name != "db" || !statuses[0].Trusted {
		t.Fatalf("statuses = %+v", statuses)
	}
	if statuses[0].Layer != "main" {
		t.Errorf("layer = %q, want main", statuses[0].Layer)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %+v", warnings)
	}
}

func TestMCPSecretSuspectBlocksPush(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "db", `{"format":2,"type":"local","command":"npx","env":{"DB_HOST":"literal"}}`)

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if !failure.Is(err, failure.CodeLoomSecretSuspect) {
		t.Fatalf("PushLoom error = %v", err)
	}
}

func TestMCPDoctorFindings(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":2,"type":"local","command":"definitely-missing","env":{"DB_HOST":"${DB_HOST}"}}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root: root, URLPolicy: allowFile,
		Probe:      func(driver.Probe) (string, error) { return "2.4.3", nil },
		EnvPresent: func(string) bool { return false },
		LookPath:   func(string) (string, error) { return "", errors.New("missing") },
		GOOS:       "windows",
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	codes := map[string]bool{}
	for _, finding := range report.Findings {
		codes[finding.Code] = true
	}
	for _, want := range []string{ops.WMCPVarMissing, ops.WMCPExeMissing, ops.DoctorMCPRestart} {
		if !codes[want] {
			t.Errorf("missing finding %s in %+v", want, report.Findings)
		}
	}
}

func TestMCPImportConvertsValues(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	repoDir := filepath.Join(root, "repos", "api")
	write(t, repoDir, ".mcp.json", `{"mcpServers":{"posgrados-railway":{"command":"npx","args":["-y","server"],"env":{"MYSQL_HOST":"real-host","MYSQL_PASSWORD":"${EXISTING}"}}}}`)
	write(t, repoDir, "opencode.json", `{"instructions":["AGENTS.md"],"mcp":{"servers":{"remote":{"type":"remote","url":"https://user-literal:pass-literal@example.com/mcp","headers":{"Authorization":"Bearer literal"}}}}}`)

	result, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", As: "knowledge", Clean: "no", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	canonical := filepath.Join(root, "loom", "knowledge", "main", "mcp", "posgrados-railway.json")
	data, err := os.ReadFile(canonical)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	def, err := mcp.Parse(data)
	if err != nil {
		t.Fatalf("canonical parse: %v", err)
	}
	if def.Env["MYSQL_HOST"] != "${POSGRADOS_RAILWAY_MYSQL_HOST}" || def.Env["MYSQL_PASSWORD"] != "${EXISTING}" {
		t.Errorf("env = %v", def.Env)
	}
	if !contains(result.MCPVars, "POSGRADOS_RAILWAY_MYSQL_HOST") {
		t.Errorf("vars = %v", result.MCPVars)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Error("the raw .mcp.json reached the loom")
	}
	importedOpen, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("imported opencode.json: %v", err)
	}
	if strings.Contains(string(importedOpen), "Bearer literal") || strings.Contains(string(importedOpen), `"mcp"`) {
		t.Errorf("the mcp section reached the copied opencode.json: %s", importedOpen)
	}
	loomDir := filepath.Join(root, "loom")
	err = filepath.WalkDir(loomDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "real-host") || strings.Contains(string(data), "Bearer literal") ||
			strings.Contains(string(data), "user-literal") || strings.Contains(string(data), "pass-literal") {
			t.Errorf("a literal MCP value reached %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Invalid JSON must never be copied to the loom, even when it has secrets.
	if err := os.RemoveAll(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api")); err != nil {
		t.Fatal(err)
	}
	write(t, repoDir, "opencode.json", `{"mcp":{"servers":{"remote":{"type":"remote","url":"https://user-literal:pass-literal@example.com/mcp","headers":{"Authorization":"Bearer literal"}}}}`)
	broken, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", As: "knowledge", Clean: "no", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ApplyImport broken opencode.json: %v", err)
	}
	foundInvalid := false
	for _, warning := range broken.Warnings {
		if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "opencode.json" {
			foundInvalid = true
		}
	}
	if !foundInvalid {
		t.Errorf("warnings = %+v, want W_MCP_INVALID with name opencode.json", broken.Warnings)
	}
	for _, entry := range broken.Plan.Entries {
		if entry.Source == "opencode.json" {
			t.Errorf("invalid opencode.json was planned: %+v", entry)
		}
	}
	err = filepath.WalkDir(loomDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "user-literal") || strings.Contains(string(data), "pass-literal") ||
			strings.Contains(string(data), "Bearer literal") {
			t.Errorf("a literal from invalid JSON reached %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMCPSecretSuspectOAuthBlocksPush(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "db", `{"format":2,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"literal"}}}`)

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if !failure.Is(err, failure.CodeLoomSecretSuspect) {
		t.Fatalf("PushLoom error = %v", err)
	}
}

func TestMCPInvalidOverrideIsSkipped(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":2,"type":"local","command":"npx","claude":{"command":"other"}}`)
	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPInvalid {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Error("an invalid override was materialized")
	}
}

func TestMCPJoinSecondMemberTrustsOnItsOwn(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	first := newLoomProject(t, r, bare)
	apiBare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: first, URL: fileURL(apiBare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, first, "db", `{"format":2,"type":"local","command":"npx"}`)
	writeMCP(t, first, "remote", `{"format":2,"type":"remote","url":"https://example.com/mcp"}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: first, Name: "claude", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent first: %v", err)
	}
	if _, err := pushLoom(t, r, first, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("pushLoom: %v", err)
	}

	parent := t.TempDir()
	joined, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL: fileURL(bare), Dir: parent, Version: "test", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}
	root := joined.Root
	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent second: %v", err)
	}
	untrusted := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPUntrusted {
			untrusted = true
		}
	}
	if !untrusted {
		t.Errorf("second member did not warn about trust: %+v", result.Warnings)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if strings.Contains(string(data), `"db"`) {
		t.Error("the local server was materialized without trust")
	}
	if !strings.Contains(string(data), `"remote"`) {
		t.Error("the remote server was not materialized")
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	// The second member confirms the local server through project :link.
	linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{
		Root: root, URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	_ = linked
	data, err = os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json after trust: %v", err)
	}
	if !strings.Contains(string(data), `"db"`) {
		t.Errorf("the trusted local server was not materialized: %s", data)
	}
}

func TestDetectOpenCodeMajor(t *testing.T) {
	cases := map[string]int{
		"1.2.3": 1,
		"2.4.3": 2,
		"":      0,
	}
	for output, want := range cases {
		probe := func(driver.Probe) (string, error) { return output, nil }
		if got := ops.DetectOpenCodeMajor(probe); got != want {
			t.Errorf("DetectOpenCodeMajor(%q) = %d, want %d", output, got, want)
		}
	}
	if got := ops.DetectOpenCodeMajor(nil); got != 0 {
		t.Errorf("DetectOpenCodeMajor(nil) = %d", got)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestMCPLegacyReposAcrossUpgrade(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	writeMCP(t, root, "wild", `{"format":1,"type":"remote","url":"https://wild.example.com/mcp","repos":["*"]}`)
	writeMCP(t, root, "scoped", `{"format":1,"type":"remote","url":"https://scoped.example.com/mcp","repos":["api"]}`)

	statuses, warnings, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatalf("ListMCP: %v", err)
	}
	if len(statuses) != 1 || statuses[0].Name != "wild" {
		t.Fatalf("statuses = %+v, want only the wildcard server", statuses)
	}
	found := false
	for _, warning := range warnings {
		if warning.Code == ops.WMCPInvalid {
			t.Errorf("a legacy repos [\"*\"] file was reported invalid: %+v", warning)
		}
		if warning.Code == ops.WMCPMigrationPending && warning.Params["name"] == "scoped" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_MCP_MIGRATION_PENDING for scoped", warnings)
	}

	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf("the legacy wildcard server was not materialized: %v", err)
	}
	if !strings.Contains(string(data), "wild") || strings.Contains(string(data), "scoped") {
		t.Errorf(".mcp.json = %s, want only wild", data)
	}
}

func TestInvalidMCPWarningIncludesRelativePath(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	secret := "do-not-print-this-value"
	writeMCP(t, root, "bad", `{"format":2,"type":"remote","url":"https://x/mcp","env":{"K":"`+secret+`"`)
	write(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
		`{"format":1,"skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	write(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/worse.json", `not json`)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	wantPaths := map[string]bool{
		"loom/knowledge/main/mcp/bad.json":      false,
		"loom/knowledge/backend/mcp/worse.json": false,
	}
	for _, warning := range result.Warnings {
		if warning.Code != ops.WMCPInvalid {
			continue
		}
		path := warning.Params["path"]
		if _, ok := wantPaths[path]; ok {
			wantPaths[path] = true
		}
		if warning.Params["name"] == "" || warning.Params["reason"] == "" {
			t.Errorf("warning params = %+v", warning.Params)
		}
		for _, value := range warning.Params {
			if strings.Contains(value, secret) {
				t.Errorf("warning leaked file content: %+v", warning.Params)
			}
		}
	}
	for path, seen := range wantPaths {
		if !seen {
			t.Errorf("warning for %s missing: %+v", path, result.Warnings)
		}
	}

	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile, Probe: func(driver.Probe) (string, error) { return "", errors.New("none") }})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	for path := range wantPaths {
		found := false
		for _, finding := range report.Findings {
			if finding.Code == ops.DoctorMCPInvalid && finding.Params["path"] == path {
				found = true
			}
			if strings.Contains(finding.Params["reason"], secret) {
				t.Errorf("doctor leaked file content: %+v", finding)
			}
		}
		if !found {
			t.Errorf("doctor finding for %s missing: %+v", path, report.Findings)
		}
	}
}
