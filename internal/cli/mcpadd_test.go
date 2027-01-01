package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

func setCLIStdin(t *testing.T, interactive bool, content string) {
	t.Helper()
	oldTerminal, oldReader := stdinIsTerminal, stdinReader
	stdinIsTerminal = func() bool { return interactive }
	stdinReader = strings.NewReader(content)
	t.Cleanup(func() {
		stdinIsTerminal, stdinReader = oldTerminal, oldReader
	})
}

func TestMCPAddCLITextJSONAndErrors(t *testing.T) {
	t.Setenv("SHELL", "/bin/bash")
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)

	input := `{"mcpServers":{"db":{"command":"npx","args":["--host=${DB_HOST:-localhost}","--token=${API_TOKEN:-sekrit}"],"env":{"DB_NAME":"app"}}}}`
	setCLIStdin(t, false, input)
	stdout, stderr, code := run("mcp", ":add")
	if code != 0 {
		t.Fatalf("mcp :add = %q/%q/%d", stdout, stderr, code)
	}
	setCommand, otherSetCommand := "read -rsp 'API_TOKEN: ' v", "Read-Host"
	if runtime.GOOS == "windows" {
		setCommand, otherSetCommand = "$v = (New-Object System.Net.NetworkCredential('', (Read-Host 'API_TOKEN' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('API_TOKEN', $v, 'User'); $env:API_TOKEN = $v; Remove-Variable v", "read -rsp"
	}
	for _, want := range []string{
		"mcpServers", "db", "loom/knowledge/main/mcp/db.json",
		"DB_NAME", "DB_HOST", "localhost", "API_TOKEN", setCommand,
		"trama agent :add <agent>",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("add output missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, otherSetCommand) {
		t.Errorf("add output included the other system's command %q:\n%s", otherSetCommand, stdout)
	}
	if strings.Contains(stdout+stderr, "sekrit") {
		t.Error("add output leaked the default value")
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sekrit") || strings.Contains(string(data), "localhost") || strings.Contains(string(data), "app") {
		t.Errorf("written file stored a literal:\n%s", data)
	}

	// Extra argument is rejected by grammar without repeating it.
	stdout, stderr, code = run("mcp", ":add", `{"mcpServers":{"x":{"command":"npx"}}}`)
	if code != 2 || !strings.Contains(stderr, "too many arguments") {
		t.Fatalf("argument block = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, "mcpServers") || strings.Contains(stderr, "{") {
		t.Errorf("error repeated the value: %q", stderr)
	}

	// Missing --file with braces/newline does not repeat the path.
	badPath := filepath.Join(t.TempDir(), "missing-{x}\nfile")
	stdout, stderr, code = run("--json", "mcp", ":add", "--file", badPath)
	if code != 1 {
		t.Fatalf("missing file = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, "missing-{x}") || strings.Contains(stderr, "missing-{x}") {
		t.Errorf("error repeated the value: %q/%q", stdout, stderr)
	}
	var envelope struct {
		OK    bool           `json:"ok"`
		Error *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "E_MCP_INPUT" {
		t.Errorf("envelope = %+v", envelope)
	}

	// JSON add: same data, dry run does not write, Claude empty warning.
	jsonInput := `{"mcpServers":{"remote":{"url":"https://example.com/mcp?key=${ANTHROPIC_API_KEY}","env":{"CAT":"x"}}}}`
	_ = jsonInput
	setCLIStdin(t, false, `{"mcpServers":{"api":{"url":"https://example.com/mcp?key=${ANTHROPIC_API_KEY}"}}}`)
	stdout, stderr, code = run("--json", "mcp", ":add", "--name", "api", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("json add dry = %q/%q/%d", stdout, stderr, code)
	}
	var addEnv struct {
		OK       bool          `json:"ok"`
		Data     mcpAddData    `json:"data"`
		Warnings []jsonWarning `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &addEnv); err != nil {
		t.Fatalf("json add: %v\n%s", err, stdout)
	}
	if !addEnv.OK || !addEnv.Data.DryRun || addEnv.Data.Form != "mcpServers" || len(addEnv.Data.Servers) != 1 ||
		len(addEnv.Data.Variables) != 1 || addEnv.Data.Variables[0].Name != "ANTHROPIC_API_KEY" ||
		addEnv.Data.NextCommand == "" {
		t.Errorf("data = %+v", addEnv.Data)
	}
	warnFound := false
	for _, warning := range addEnv.Warnings {
		if warning.Code == "W_MCP_VAR_CLAUDE_EMPTY" {
			warnFound = true
		}
	}
	if !warnFound {
		t.Errorf("warnings = %+v", addEnv.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "api.json")); !os.IsNotExist(err) {
		t.Error("dry run wrote a file")
	}
	// JSON existing file conflict.
	setCLIStdin(t, false, `{"mcpServers":{"db":{"command":"npx"}}}`)
	stdout, stderr, code = run("--json", "mcp", ":add")
	if code != 1 || stderr != "" {
		t.Fatalf("existing = %q/%q/%d", stdout, stderr, code)
	}
	var conflict struct {
		OK    bool           `json:"ok"`
		Error *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.OK || conflict.Error == nil || conflict.Error.Code != "E_MCP_EXISTS" {
		t.Errorf("conflict = %+v", conflict)
	}
}

func TestMCPAddFromFileAndTerminalChoice(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	readme := filepath.Join(t.TempDir(), "README.md")
	content := "# Servers\n\n```json\n{\"mcpServers\":{\"first\":{\"command\":\"npx\"}}}\n```\n\n```\n{\"mcpServers\":{\"second\":{\"url\":\"https://example.com/mcp\"}}}\n```\n"
	if err := os.WriteFile(readme, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// Non-terminal with several blocks fails without prompting.
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("mcp", ":add", "--file", readme)
	if code != 1 || !strings.Contains(stderr, "several JSON blocks") && !strings.Contains(stderr, "2 JSON blocks") {
		t.Fatalf("multiple blocks = %q/%q/%d", stdout, stderr, code)
	}
	// Terminal selection reads the choice number.
	setCLIStdin(t, true, "2\n")
	stdout, stderr, code = run("mcp", ":add", "--file", readme)
	if code != 0 {
		t.Fatalf("terminal add = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "second.json")); err != nil {
		t.Errorf("second block not chosen: %v\n%s\n%s", err, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "first.json")); !os.IsNotExist(err) {
		t.Error("first block was written too")
	}
	// Interactive paste prints the end-of-input hint for the current platform and terminates at closing braces.
	setCLIStdin(t, true, "{\"mcpServers\":{\"pasted\":{\"command\":\"npx\"}}}\n{\"left\":1}\n")
	stdout, stderr, code = run("mcp", ":add")
	if code != 0 {
		t.Fatalf("pasted add = %q/%q/%d", stdout, stderr, code)
	}
	hint, otherHint := "Ctrl+D", "Ctrl+Z"
	if runtime.GOOS == "windows" {
		hint, otherHint = "Ctrl+Z followed by Enter", "Ctrl+D"
	}
	if !strings.Contains(stderr, hint) {
		t.Errorf("hint missing: %q", stderr)
	}
	if strings.Contains(stderr, otherHint) {
		t.Errorf("hint included the other platform's text %q: %q", otherHint, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "pasted.json")); err != nil {
		t.Error("pasted block was not written")
	}
}

func TestMCPShowCLITextAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secret = "sk-" + "clishowsecret1234"
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--token", "-`+secret+`"],
  "env": {"DB_HOST": "${DB_HOST}"}
}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad.json", `{"format":"cherenkov-1"`)
	stdout, stderr, code := run("mcp", ":show", "db")
	if code != 0 || stderr != "" {
		t.Fatalf("show = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{"knowledge/main/mcp/db.json", "DB_HOST", "canonical definition", "Claude Code", "OpenCode", "***"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("show output missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, secret) {
		t.Error("show leaked the secret")
	}
	stdout, stderr, code = run("--json", "mcp", ":show", "db")
	if code != 0 || stderr != "" {
		t.Fatalf("json show = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, secret) {
		t.Error("json show leaked the secret")
	}
	var showEnv struct {
		OK   bool        `json:"ok"`
		Data mcpShowData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &showEnv); err != nil {
		t.Fatalf("json show: %v\n%s", err, stdout)
	}
	if !showEnv.OK || len(showEnv.Data.Servers) != 1 || !showEnv.Data.Servers[0].Valid ||
		len(showEnv.Data.Servers[0].Definition) == 0 || len(showEnv.Data.Servers[0].Claude) == 0 ||
		len(showEnv.Data.Servers[0].OpenCode) == 0 {
		t.Errorf("data = %+v", showEnv.Data)
	}
	if showEnv.Data.Servers[0].Systems == nil || showEnv.Data.Servers[0].Repos == nil || showEnv.Data.Servers[0].Variables == nil {
		t.Error("show lists are null instead of []")
	}
	// Invalid file: reason only.
	stdout, stderr, code = run("mcp", ":show", "bad")
	if code != 0 || !strings.Contains(stdout, "invalid definition") {
		t.Fatalf("show bad = %q/%q/%d", stdout, stderr, code)
	}
	// Unknown server.
	stdout, stderr, code = run("--json", "mcp", ":show", "missing")
	if code != 1 {
		t.Fatalf("show missing = %q/%q/%d", stdout, stderr, code)
	}
	var missing struct {
		OK    bool           `json:"ok"`
		Error *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &missing); err != nil {
		t.Fatal(err)
	}
	if missing.OK || missing.Error == nil || missing.Error.Code != "E_MCP_UNKNOWN" {
		t.Errorf("missing = %+v", missing)
	}
}

func TestMCPRemoveCLIConfirmation(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	target := filepath.Join(root, "loom", "knowledge", "main", "mcp", "db.json")
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	// Non-terminal text refuses.
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("mcp", ":remove", "db")
	if code != 2 || !strings.Contains(stderr, "confirm") {
		t.Fatalf("non-terminal remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error("non-terminal remove deleted the file")
	}
	// JSON cancels without deleting.
	stdout, stderr, code = run("--json", "mcp", ":remove", "db")
	if code != 0 || stderr != "" {
		t.Fatalf("json remove = %q/%q/%d", stdout, stderr, code)
	}
	var envData struct {
		OK   bool          `json:"ok"`
		Data mcpRemoveData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envData); err != nil {
		t.Fatal(err)
	}
	if !envData.OK || !envData.Data.Cancelled || envData.Data.Removed {
		t.Errorf("json remove data = %+v", envData.Data)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error("json remove deleted the file")
	}
	// Terminal cancel keeps it.
	setCLIStdin(t, true, "n\n")
	stdout, stderr, code = run("mcp", ":remove", "db")
	if code != 0 || !strings.Contains(stdout, "was not removed") || !strings.Contains(stderr, "db.json") {
		t.Fatalf("cancel remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error("cancel remove deleted the file")
	}
	// Terminal confirm removes and reminds to link.
	setCLIStdin(t, true, "y\n")
	stdout, stderr, code = run("mcp", ":remove", "db")
	if code != 0 || !strings.Contains(stdout, "removed MCP server db") || !strings.Contains(stdout, "trama project :link") {
		t.Fatalf("remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("confirmed remove kept the file")
	}
	// Ambiguous across layers needs --knowledge.
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/dup.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/dup.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	setCLIStdin(t, true, "y\n")
	stdout, stderr, code = run("mcp", ":remove", "dup")
	if code != 1 || !strings.Contains(stderr, "several layers") {
		t.Fatalf("ambiguous = %q/%q/%d", stdout, stderr, code)
	}
	setCLIStdin(t, true, "y\n")
	stdout, stderr, code = run("mcp", ":remove", "--knowledge", "backend", "dup")
	if code != 0 {
		t.Fatalf("layer remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "dup.json")); err != nil {
		t.Error("layer remove touched main")
	}
}

func TestMCPHelpMentionsNewActions(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	run := func(args ...string) (string, string, int) {
		var stdout, stderr strings.Builder
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{})
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("mcp", "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, ":add") || !strings.Contains(stdout, ":show") || !strings.Contains(stdout, ":remove") {
		t.Fatalf("mcp help = %q/%q/%d", stdout, stderr, code)
	}
	for _, action := range []string{"add", "show", "remove"} {
		stdout, stderr, code := run("mcp", ":"+action, "--help")
		if code != 0 || stderr != "" || !strings.Contains(stdout, "trama mcp :"+action) {
			t.Errorf("help %s = %q/%q/%d", action, stdout, stderr, code)
		}
	}
}

func TestMCPShowMasksReferenceQuerySecretsTextAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secret = "invented-cli-query-5521"
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "${BASE}/mcp?page=2&token=`+secret+`"
}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/local.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--url=${B}/x?a=1&key=`+secret+`"]
}`)
	for _, name := range []string{"remote", "local"} {
		t.Run(name+" text", func(t *testing.T) {
			stdout, stderr, code := run("mcp", ":show", name)
			if code != 0 || stderr != "" {
				t.Fatalf("show = %q/%q/%d", stdout, stderr, code)
			}
			if strings.Contains(stdout, secret) {
				t.Errorf("show leaked secret:\n%s", stdout)
			}
			if !strings.Contains(stdout, "***") {
				t.Errorf("show output has no ***:\n%s", stdout)
			}
		})
		t.Run(name+" json", func(t *testing.T) {
			stdout, stderr, code := run("--json", "mcp", ":show", name)
			if code != 0 || stderr != "" {
				t.Fatalf("json show = %q/%q/%d", stdout, stderr, code)
			}
			if strings.Contains(stdout, secret) {
				t.Errorf("json show leaked secret:\n%s", stdout)
			}
			if !strings.Contains(stdout, "***") {
				t.Errorf("json output has no ***:\n%s", stdout)
			}
		})
	}
}

func TestMCPAddTokenNamesNotEchoedTextAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	_, _, run := newCLIMCPProject(t, env)
	token := "ghp_" + "inventedtoken445566"
	cases := map[string]string{
		"root key":    `{"mcpServers":{},"` + token + `":1}`,
		"field name":  `{"mcpServers":{"srv":{"command":"npx","` + token + `":"x"}}}`,
		"header key":  `{"mcpServers":{"srv":{"url":"https://x","headers":{"` + token + `":"x"}}}}`,
		"env key":     `{"mcpServers":{"srv":{"command":"npx","env":{"` + token + `":"x"}}}}`,
		"server name": `{"mcpServers":{"` + token + `":{"command":"npx"}}}`,
	}
	for name, input := range cases {
		t.Run(name+" text", func(t *testing.T) {
			setCLIStdin(t, false, input)
			stdout, stderr, code := run("mcp", ":add")
			if code == 0 {
				t.Fatalf("add succeeded: %q/%q", stdout, stderr)
			}
			if strings.Contains(stdout+stderr, token) {
				t.Errorf("text error echoed token: %q/%q", stdout, stderr)
			}
		})
		t.Run(name+" json", func(t *testing.T) {
			setCLIStdin(t, false, input)
			stdout, stderr, code := run("--json", "mcp", ":add")
			if code == 0 {
				t.Fatalf("json add succeeded: %q/%q", stdout, stderr)
			}
			if strings.Contains(stdout+stderr, token) {
				t.Errorf("json error echoed token: %q/%q", stdout, stderr)
			}
		})
	}
	setCLIStdin(t, false, "")
	for _, args := range [][]string{{"mcp", ":show", token}, {"--json", "mcp", ":show", token}} {
		stdout, stderr, code := run(args...)
		if code == 0 {
			t.Fatalf("show %v succeeded: %q/%q", args, stdout, stderr)
		}
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("show %v echoed token: %q/%q", args, stdout, stderr)
		}
	}
}

func TestMCPShowVariableStatusLanguage(t *testing.T) {
	base := v2CLIEnv(t)
	const present = "TRAMA_TEST_SHOW_PRESENT_991"
	const missing = "TRAMA_TEST_SHOW_UNDEFINED_991"
	t.Setenv(present, "1")
	if _, ok := os.LookupEnv(missing); ok {
		t.Skip("test variable is already defined in the environment")
	}
	esEnv := func(name string) string {
		if name == "TRAMA_LANG" {
			return "es"
		}
		return base(name)
	}
	_, root, run := newCLIMCPProject(t, esEnv)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--a=${`+present+`}", "--b=${`+missing+`}"]
}`)
	stdout, stderr, code := run("mcp", ":show", "db")
	if code != 0 || stderr != "" {
		t.Fatalf("show = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "variable "+present+": [DEFINED - SET]") {
		t.Errorf("Spanish show output missing fixed present status:\n%s", stdout)
	}
	if !strings.Contains(stdout, "variable "+missing+": [UNDEFINED - UNSET]") {
		t.Errorf("Spanish show output missing fixed missing status:\n%s", stdout)
	}
	for _, word := range []string{"definida", "falta"} {
		if strings.Contains(stdout, word) {
			t.Errorf("Spanish show output translated the status label (%s):\n%s", word, stdout)
		}
	}
	_, rootEn, runEn := newCLIMCPProject(t, base)
	writeCLIFile(t, filepath.Join(rootEn, "loom"), "knowledge/main/mcp/db.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--a=${`+present+`}", "--b=${`+missing+`}"]
}`)
	stdout, stderr, code = runEn("mcp", ":show", "db")
	if code != 0 || stderr != "" {
		t.Fatalf("English show = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "variable "+present+": [DEFINED - SET]") ||
		!strings.Contains(stdout, "variable "+missing+": [UNDEFINED - UNSET]") {
		t.Errorf("English show output missing fixed statuses:\n%s", stdout)
	}
}

func TestMCPAddNextCommandLanguage(t *testing.T) {
	base := v2CLIEnv(t)
	_, _, runEn := newCLIMCPProject(t, base)
	setCLIStdin(t, false, `{"mcpServers":{"en":{"command":"npx"}}}`)
	stdout, stderr, code := runEn("mcp", ":add")
	if code != 0 || stderr != "" {
		t.Fatalf("English add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "trama agent :add <agent>") || strings.Contains(stdout, "<agente>") {
		t.Errorf("English next command = %q", stdout)
	}
	setCLIStdin(t, false, `{"mcpServers":{"enjson":{"command":"npx"}}}`)
	stdout, stderr, code = runEn("--json", "mcp", ":add")
	if code != 0 || stderr != "" {
		t.Fatalf("English json add = %q/%q/%d", stdout, stderr, code)
	}
	var enEnv struct {
		OK   bool       `json:"ok"`
		Data mcpAddData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &enEnv); err != nil {
		t.Fatalf("json add: %v\n%s", err, stdout)
	}
	if enEnv.Data.NextCommand != "trama agent :add <agent>" {
		t.Errorf("English json next_command = %q", enEnv.Data.NextCommand)
	}

	esEnv := func(name string) string {
		if name == "TRAMA_LANG" {
			return "es"
		}
		return base(name)
	}
	_, _, runEs := newCLIMCPProject(t, esEnv)
	setCLIStdin(t, false, `{"mcpServers":{"es":{"command":"npx"}}}`)
	stdout, stderr, code = runEs("mcp", ":add")
	if code != 0 || stderr != "" {
		t.Fatalf("Spanish add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "trama agent :add <agente>") || strings.Contains(stdout, "<agent>") {
		t.Errorf("Spanish next command = %q", stdout)
	}
	setCLIStdin(t, false, `{"mcpServers":{"esjson":{"command":"npx"}}}`)
	stdout, stderr, code = runEs("--json", "mcp", ":add")
	if code != 0 || stderr != "" {
		t.Fatalf("Spanish json add = %q/%q/%d", stdout, stderr, code)
	}
	var esEnvData struct {
		OK   bool       `json:"ok"`
		Data mcpAddData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &esEnvData); err != nil {
		t.Fatalf("json add: %v\n%s", err, stdout)
	}
	if esEnvData.Data.NextCommand != "trama agent :add <agent>" {
		t.Errorf("Spanish json next_command = %q", esEnvData.Data.NextCommand)
	}
}

func writeTempServerJSON(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "server.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMCPAddServerJSONTextJSONAndDryRun(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secretToken = "sk-" + "inventedCLI1234"
	serverJSON := `{
  "name": "io.example/demo",
  "description": "metadata must not be printed",
  "packages": [{
    "registryType": "npm",
    "identifier": "@scope/demo",
    "version": "1.0.0",
    "transport": {"type": "stdio"},
    "environmentVariables": [
      {"name": "DEMO_TOKEN", "isRequired": true, "isSecret": true},
      {"name": "DEMO_MODE", "default": "fast", "choices": ["fast", "slow"]}
    ],
    "packageArguments": [
      {"type": "positional", "valueHint": "dir", "isRequired": true, "isRepeated": true}
    ]
  }]
}`
	file := writeTempServerJSON(t, serverJSON)
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("mcp", ":add", "--file", file)
	if code != 0 {
		t.Fatalf("text add = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		"server.json (2025-12-11)", "assuming version 2025-12-11",
		"server.json name field", "demo", "chosen option: npm @scope/demo@1.0.0",
		"repeatable argument dir included once", "DEMO_TOKEN", "DEMO_DIR",
		"omitted optional DEMO_MODE", "fast, slow",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text output missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout+stderr, "metadata must not be printed") {
		t.Error("metadata was printed")
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"DEMO_DIR"`) && !strings.Contains(string(data), `"${DEMO_DIR}"`) {
		t.Errorf("written file = %s", data)
	}
	if strings.Contains(string(data), "DEMO_MODE") {
		t.Errorf("omitted optional was written: %s", data)
	}

	// JSON output on a fresh project includes the same data and empty lists as [].
	_, rootJSON, runJSON := newCLIMCPProject(t, env)
	setCLIStdin(t, false, "")
	stdout, stderr, code = runJSON("--json", "mcp", ":add", "--file", file, "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("json dry = %q/%q/%d", stdout, stderr, code)
	}
	var envData struct {
		OK   bool       `json:"ok"`
		Data mcpAddData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envData); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envData.OK || !envData.Data.DryRun || envData.Data.SchemaVersion != "2025-12-11" || !envData.Data.SchemaAssumed ||
		!strings.HasPrefix(envData.Data.Form, "server.json (") {
		t.Errorf("data = %+v", envData.Data)
	}
	if len(envData.Data.Servers) != 1 {
		t.Fatalf("servers = %+v", envData.Data.Servers)
	}
	server := envData.Data.Servers[0]
	if !server.NameDerived || server.ChosenOption != "npm @scope/demo@1.0.0" ||
		len(server.OmittedOptions) != 0 || server.OmittedOptions == nil ||
		len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "DEMO_MODE" ||
		len(server.OmittedOptionals[0].Choices) != 2 || len(server.RepeatedArgs) != 1 || server.RepeatedArgs[0] != "dir" {
		t.Errorf("server data = %+v", server)
	}
	if _, err := os.Stat(filepath.Join(rootJSON, "loom", "knowledge", "main", "mcp", "demo.json")); !os.IsNotExist(err) {
		t.Error("dry run wrote a file")
	}
	// No secret from value/default in file, stdout, stderr or JSON.
	secretInput := `{
  "name": "io.example/secretive",
  "packages": [{
    "registryType": "npm", "identifier": "pkg", "version": "1.0.0", "transport": {"type": "stdio"},
    "environmentVariables": [
      {"name": "API_KEY", "value": "inventedValueCLI7781"},
      {"name": "PLAIN", "default": "` + secretToken + `", "isRequired": true}
    ]
  }],
  "remotes": [{"type": "streamable-http", "url": "https://api.example.com/mcp", "headers": [{"name": "Authorization", "value": "Bearer inventedHeaderCLI7781", "isRequired": true}]}]
}`
	// Choose the package via terminal input when multiple options exist.
	secretFile := writeTempServerJSON(t, secretInput)
	for _, args := range [][]string{
		{"mcp", ":add", "--file", secretFile, "--dry-run"},
		{"mcp", ":add", "--file", secretFile},
	} {
		setCLIStdin(t, true, "1\n")
		stdout, stderr, code = run(args...)
		if code != 0 {
			t.Fatalf("secret run %v = %q/%q/%d", args, stdout, stderr, code)
		}
		for _, needle := range []string{"inventedValueCLI7781", secretToken, "inventedHeaderCLI7781"} {
			if strings.Contains(stdout+stderr, needle) {
				t.Errorf("secret run %v leaked %q: %q/%q", args, needle, stdout, stderr)
			}
		}
		if strings.Contains(stdout, "secretive") && strings.Contains(stdout, "Authorization") && !strings.Contains(stdout, "${") {
			t.Errorf("unexpected definition output: %s", stdout)
		}
		if args[len(args)-1] == "--dry-run" {
			if _, statErr := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "secretive.json")); !os.IsNotExist(statErr) {
				t.Error("dry run wrote a file")
			}
		}
	}
	// JSON and --dry-run never show the invented secrets either.
	_, rootSecretJSON, runSecretJSON := newCLIMCPProject(t, env)
	jsonSecret := `{
  "name": "io.example/jsonsecret",
  "packages": [{
    "registryType": "npm", "identifier": "pkg", "version": "1.0.0", "transport": {"type": "stdio"},
    "environmentVariables": [
      {"name": "API_KEY", "value": "inventedValueCLI7781"},
      {"name": "PLAIN", "default": "` + secretToken + `", "isRequired": true}
    ]
  }]
}`
	jsonSecretFile := writeTempServerJSON(t, jsonSecret)
	setCLIStdin(t, false, "")
	stdout, stderr, code = runSecretJSON("--json", "mcp", ":add", "--file", jsonSecretFile, "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("json secret dry = %q/%q/%d", stdout, stderr, code)
	}
	for _, needle := range []string{"inventedValueCLI7781", secretToken} {
		if strings.Contains(stdout+stderr, needle) {
			t.Errorf("json secret dry leaked %q: %s/%s", needle, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(rootSecretJSON, "loom", "knowledge", "main", "mcp", "jsonsecret.json")); !os.IsNotExist(err) {
		t.Error("json dry run wrote a file")
	}
}

func TestMCPAddServerJSONInteractiveQuestionsFromPaste(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	serverJSON := `{"name":"io.example/ask","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"FIRST","default":"a"},{"name":"SECOND","default":"b"}]}]}`
	setCLIStdin(t, true, serverJSON+"\ny\nn\n")
	stdout, stderr, code := run("mcp", ":add")
	if code != 0 {
		t.Fatalf("pasted add = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{"Include FIRST? [y/N]", "Include SECOND? [y/N]", "optional FIRST", "secret: no"} {
		if !strings.Contains(stderr+stdout, want) {
			t.Errorf("question output missing %q:\nstdout=%s\nstderr=%s", want, stdout, stderr)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "ask.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"FIRST": "${FIRST}"`) || strings.Contains(string(data), `"SECOND"`) {
		t.Errorf("answers not applied after paste:\n%s", data)
	}
	if !strings.Contains(stdout, "omitted optional SECOND") {
		t.Errorf("omitted optional not listed:\n%s", stdout)
	}

	// Spanish question text and default no.
	base := v2CLIEnv(t)
	esEnv := func(name string) string {
		if name == "TRAMA_LANG" {
			return "es"
		}
		return base(name)
	}
	_, rootEs, runEs := newCLIMCPProject(t, esEnv)
	esJSON := `{"name":"io.example/es","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"MODE","default":"a","isSecret":true}]}]}`
	file := writeTempServerJSON(t, esJSON)
	setCLIStdin(t, true, "s\n")
	stdout, stderr, code = runEs("mcp", ":add", "--file", file)
	if code != 0 {
		t.Fatalf("Spanish add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stderr, "¿Incluir MODE? [s/N]") || !strings.Contains(stderr, "secreto: sí") {
		t.Errorf("Spanish question = %q / %q", stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(rootEs, "loom", "knowledge", "main", "mcp", "es.json")); err != nil {
		t.Error("Spanish included optional not written")
	}
	setCLIStdin(t, true, "\n")
	stdout, stderr, code = runEs("mcp", ":add", "--file", file, "--name", "es2")
	if code != 0 {
		t.Fatalf("Spanish default no = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "opcional omitido ES2_MODE") {
		t.Errorf("Spanish default no output = %s", stdout)
	}
}

func TestMCPAddServerJSONMultipleOptionsTerminalAndNoTerminal(t *testing.T) {
	env := v2CLIEnv(t)
	fixturePath, err := filepath.Abs(filepath.Join("..", "mcp", "testdata", "serverjson", "doc-server-with-remote-and-package-options.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, root, run := newCLIMCPProject(t, env)
	file := fixturePath
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("mcp", ":add", "--file", file)
	if code != 1 {
		t.Fatalf("non-terminal multiple = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{"npm @example/hybrid-mcp-server@1.5.0", "streamable-http mcp.anonymous.modelcontextprotocol.io"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("error missing %q: %q", want, stderr)
		}
	}
	stdout, stderr, code = run("--json", "mcp", ":add", "--file", file)
	if code != 1 || stderr != "" {
		t.Fatalf("json multiple = %q/%q/%d", stdout, stderr, code)
	}
	var envErr struct {
		OK    bool           `json:"ok"`
		Error *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envErr); err != nil {
		t.Fatal(err)
	}
	if envErr.OK || envErr.Error == nil || envErr.Error.Code != "E_MCP_OPTION" {
		t.Errorf("json multiple error = %+v", envErr)
	}
	// Terminal lists options, asks the number and then the optional header.
	setCLIStdin(t, true, "2\nn\n")
	stdout, stderr, code = run("mcp", ":add", "--file", file)
	if code != 0 {
		t.Fatalf("terminal multiple = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		"1) npm: @example/hybrid-mcp-server@1.5.0",
		"2) streamable-http: mcp.anonymous.modelcontextprotocol.io",
		"chosen option: streamable-http",
		"omitted options: npm, sse",
		"omitted optional HYBRID_MCP_X_REGION",
	} {
		if !strings.Contains(stderr+stdout, want) {
			t.Errorf("terminal output missing %q:\nstdout=%s\nstderr=%s", want, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "hybrid-mcp.json")); err != nil {
		t.Error("chosen remote not written")
	}
	// JSON has no questions and omits optionals; single usable option picks it.
	single := writeTempServerJSON(t, `{"name":"io.example/only","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"OPT","default":"x"}]}]}`)
	setCLIStdin(t, false, "")
	stdout, stderr, code = run("--json", "mcp", ":add", "--file", single)
	if code != 0 || stderr != "" {
		t.Fatalf("json single = %q/%q/%d", stdout, stderr, code)
	}
	var singleEnv struct {
		OK   bool       `json:"ok"`
		Data mcpAddData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &singleEnv); err != nil {
		t.Fatal(err)
	}
	if !singleEnv.OK || len(singleEnv.Data.Servers) != 1 || len(singleEnv.Data.Servers[0].OmittedOptionals) != 1 ||
		singleEnv.Data.Servers[0].OmittedOptionals[0].Name != "OPT" ||
		singleEnv.Data.Servers[0].OmittedOptionals[0].Choices == nil {
		t.Errorf("json single data = %+v", singleEnv.Data)
	}
}

func TestMCPAddP26TextAndJSONNoLeak(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const literal = "invented literal secret 5521"
	input := `{"mcpServers":{"srv":{"command":"sh","args":["API_KEY=` + literal + ` orden"]}}}`
	setCLIStdin(t, false, input)
	stdout, stderr, code := run("mcp", ":add")
	if code != 1 {
		t.Fatalf("literal add = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stderr, "${API_KEY}") || strings.Contains(stdout+stderr, literal) {
		t.Errorf("rejection message = %q/%q", stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json")); !os.IsNotExist(err) {
		t.Error("rejected input wrote a file")
	}
	setCLIStdin(t, false, input)
	stdout, stderr, code = run("--json", "mcp", ":add")
	if code != 1 || strings.Contains(stdout+stderr, literal) {
		t.Fatalf("json literal add = %q/%q/%d", stdout, stderr, code)
	}
	var envErr struct {
		OK    bool           `json:"ok"`
		Error *jsonErrorData `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envErr); err != nil {
		t.Fatal(err)
	}
	if envErr.OK || envErr.Error == nil || envErr.Error.Code != "E_MCP_SECRET" {
		t.Errorf("json error = %+v", envErr)
	}
	kept := `{"mcpServers":{"srv":{"command":"sh","args":["API_KEY=${API_KEY} server"]}}}`
	setCLIStdin(t, false, kept)
	stdout, stderr, code = run("mcp", ":add")
	if code != 0 {
		t.Fatalf("reference add = %q/%q/%d", stdout, stderr, code)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "API_KEY=${API_KEY} server") {
		t.Errorf("argument was not preserved whole:\n%s", data)
	}
}

func TestMCPAddAndRemoveUnknownLayerMessage(t *testing.T) {
	env := v2CLIEnv(t)
	_, _, run := newCLIMCPProject(t, env)
	setCLIStdin(t, false, "")

	want := i18n.T("en", "error.knowledge.missing", map[string]string{"knowledge": "nope"})
	if strings.Contains(want, "repository") || strings.Contains(want, "{repo}") {
		t.Fatalf("missing-layer message names a repository: %q", want)
	}
	cases := []struct {
		name string
		args []string
	}{
		{"add unknown layer", []string{"mcp", ":add", "--knowledge", "nope"}},
		{"remove unknown layer", []string{"mcp", ":remove", "--knowledge", "nope", "db"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" text", func(t *testing.T) {
			stdout, stderr, code := run(tc.args...)
			if code != 1 || stdout != "" || !strings.Contains(stderr, want) ||
				strings.Contains(stderr, "repository") || strings.Contains(stderr, "referenced by") {
				t.Errorf("%v = %q/%q/%d, want %q", tc.args, stdout, stderr, code, want)
			}
		})
		t.Run(tc.name+" json", func(t *testing.T) {
			args := append([]string{"--json"}, tc.args...)
			stdout, stderr, code := run(args...)
			if code != 1 || stderr != "" {
				t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
			}
			var envelope struct {
				OK    bool           `json:"ok"`
				Error *jsonErrorData `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.OK || envelope.Error == nil ||
				envelope.Error.Code != failure.CodeKnowledgeUnknown ||
				envelope.Error.Message != want ||
				envelope.Error.Params["knowledge"] != "nope" {
				t.Errorf("%v json error = %+v", args, envelope.Error)
			}
			if _, hasRepo := envelope.Error.Params["repo"]; hasRepo {
				t.Errorf("%v json error carries repo: %+v", args, envelope.Error.Params)
			}
		})
	}
}
