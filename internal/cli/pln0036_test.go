package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

func setStdoutIsTerminal(t *testing.T, terminal bool) {
	t.Helper()
	old := stdoutIsTerminal
	stdoutIsTerminal = func(io.Writer) bool { return terminal }
	t.Cleanup(func() { stdoutIsTerminal = old })
}

// definitionText extracts the canonical definition JSON printed between two
// known marker lines of the English text output.
func definitionText(t *testing.T, lang, stdout, nextKey string) string {
	t.Helper()
	lines := strings.Split(stdout, "\n")
	start := -1
	startMarker := i18n.T(lang, "cli.mcp.show.definition", nil)
	nextMarker := i18n.T(lang, nextKey, nil)
	for i, line := range lines {
		if line == startMarker {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("definition marker %q not found in:\n%s", startMarker, stdout)
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if lines[i] == nextMarker {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func parseDefinition(t *testing.T, text string) map[string]any {
	t.Helper()
	if !json.Valid([]byte(text)) {
		t.Fatalf("definition is not valid JSON:\n%s", text)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("definition JSON: %v\n%s", err, text)
	}
	return out
}

func localShowServer(args, env string) string {
	return `{"format":"cherenkov-1","type":"local","command":"npx"` + args + env + `}`
}

func TestPln0036StatesInEnvHeadersArgsAndURL(t *testing.T) {
	const present = "TRAMA_TEST_PLN0036_SET"
	const empty = "TRAMA_TEST_PLN0036_EMPTY"
	const missing = "TRAMA_TEST_PLN0036_UNDEFINED"
	t.Setenv(present, "invented-set-value-3601")
	t.Setenv(empty, "")
	if _, ok := os.LookupEnv(missing); ok {
		t.Skip("test variable is already defined in the environment")
	}
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/local.json", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["${TRAMA_LOOM}/x", "--p=${`+present+`}", "--e=${`+empty+`}", "--m=${`+missing+`}"],
  "env": {"P": "${`+present+`}", "E": "${`+empty+`}", "M": "${`+missing+`}"}
}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/${`+present+`}/${`+empty+`}/${`+missing+`}",
  "headers": {"Authorization": "Bearer ${`+present+`}", "X-E": "${`+empty+`}", "X-M": "${`+missing+`}"}
}`)

	stdout, stderr, code := run("mcp", ":show")
	if code != 0 || stderr != "" {
		t.Fatalf("show all = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		"variable " + present + ": [DEFINED - SET]",
		"variable " + empty + ": [DEFINED - UNSET]",
		"variable " + missing + ": [UNDEFINED - UNSET]",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("show output missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "invented-set-value-3601") {
		t.Errorf("hidden show leaked value:\n%s", stdout)
	}
	// Without a name: no translations.
	for _, key := range []string{"cli.mcp.show.claude", "cli.mcp.show.opencode"} {
		if strings.Contains(stdout, i18n.T("en", key, nil)) {
			t.Errorf("show all printed %s:\n%s", key, stdout)
		}
	}

	// Hidden definition replaces references in args, env, url and headers.
	stdout, stderr, code = run("mcp", ":show", "local")
	if code != 0 || stderr != "" {
		t.Fatalf("show local = %q/%q/%d", stdout, stderr, code)
	}
	defText := definitionText(t, "en", stdout, "cli.mcp.show.claude")
	def := parseDefinition(t, defText)
	args, _ := def["args"].([]any)
	if len(args) != 4 {
		t.Fatalf("args = %#v", def["args"])
	}
	if got := args[0]; got != "${TRAMA_LOOM}/x" {
		t.Errorf("TRAMA_LOOM was changed: %v", got)
	}
	wantArgs := []string{
		"${TRAMA_LOOM}/x",
		"--p=" + present + " [DEFINED - SET]",
		"--e=" + empty + " [DEFINED - UNSET]",
		"--m=" + missing + " [UNDEFINED - UNSET]",
	}
	for i, want := range wantArgs {
		if got := args[i]; got != want {
			t.Errorf("args[%d] = %q, want %q", i, got, want)
		}
	}
	envMap, _ := def["env"].(map[string]any)
	if envMap["P"] != present+" [DEFINED - SET]" || envMap["E"] != empty+" [DEFINED - UNSET]" || envMap["M"] != missing+" [UNDEFINED - UNSET]" {
		t.Errorf("env = %#v", envMap)
	}

	stdout, stderr, code = run("mcp", ":show", "remote")
	if code != 0 || stderr != "" {
		t.Fatalf("show remote = %q/%q/%d", stdout, stderr, code)
	}
	def = parseDefinition(t, definitionText(t, "en", stdout, "cli.mcp.show.claude"))
	if got := def["url"]; got != "https://example.com/"+present+" [DEFINED - SET]/"+empty+" [DEFINED - UNSET]/"+missing+" [UNDEFINED - UNSET]" {
		t.Errorf("url = %v", got)
	}
	headers, _ := def["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer "+present+" [DEFINED - SET]" ||
		headers["X-E"] != empty+" [DEFINED - UNSET]" || headers["X-M"] != missing+" [UNDEFINED - UNSET]" {
		t.Errorf("headers = %#v", headers)
	}

	// JSON keeps references and the *** mask, and adds name and set.
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/masked.json",
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["--token","invented-literal-json-3601","--p=${`+present+`}"]}`)
	stdout, stderr, code = run("--json", "mcp", ":show")
	if code != 0 || stderr != "" {
		t.Fatalf("json show all = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, "invented-set-value-3601") || strings.Contains(stdout, "invented-literal-json-3601") {
		t.Errorf("json show leaked a value:\n%s", stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("json: %v", err)
	}
	data := raw["data"].(map[string]any)
	if data["name"] != "" {
		t.Errorf("top-level name = %v, want empty", data["name"])
	}
	servers := data["servers"].([]any)
	if len(servers) != 3 {
		t.Fatalf("servers = %d, want 3", len(servers))
	}
	foundLocal, foundMasked := false, false
	for _, item := range servers {
		server := item.(map[string]any)
		if server["name"] == "" {
			t.Error("server has no name field")
		}
		if _, ok := server["claude"]; ok {
			t.Errorf("show all without name included claude: %v", server["name"])
		}
		if _, ok := server["opencode"]; ok {
			t.Errorf("show all without name included opencode: %v", server["name"])
		}
		vars, _ := server["variables"].([]any)
		for _, rawVar := range vars {
			v := rawVar.(map[string]any)
			if _, ok := v["set"]; !ok {
				t.Errorf("variable has no set field: %#v", v)
			}
			if v["name"] == present && (v["defined"] != true || v["set"] != true) {
				t.Errorf("present variable = %#v", v)
			}
			if v["name"] == empty && (v["defined"] != true || v["set"] != false) {
				t.Errorf("empty variable = %#v", v)
			}
			if v["name"] == missing && (v["defined"] != false || v["set"] != false) {
				t.Errorf("missing variable = %#v", v)
			}
		}
		if server["name"] == "local" {
			foundLocal = true
			definition := server["definition"].(map[string]any)
			argsJSON, _ := json.Marshal(definition["args"])
			if !strings.Contains(string(argsJSON), "${"+present+"}") || !strings.Contains(string(argsJSON), "${TRAMA_LOOM}") {
				t.Errorf("json definition did not keep references: %s", argsJSON)
			}
		}
		if server["name"] == "masked" {
			foundMasked = true
			if !strings.Contains(stdout, "***") {
				t.Error("json definition did not mask literal secret")
			}
		}
	}
	if !foundLocal || !foundMasked {
		t.Errorf("json servers missing local/masked: %s", stdout)
	}

	// Named JSON adds claude and opencode.
	stdout, stderr, code = run("--json", "mcp", ":show", "local")
	if code != 0 || stderr != "" {
		t.Fatalf("json show local = %q/%q/%d", stdout, stderr, code)
	}
	raw = nil
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	data = raw["data"].(map[string]any)
	if data["name"] != "local" {
		t.Errorf("named top-level name = %v", data["name"])
	}
	first := data["servers"].([]any)[0].(map[string]any)
	if first["name"] != "local" {
		t.Errorf("entry name = %v", first["name"])
	}
	if _, ok := first["claude"]; !ok {
		t.Error("named json show has no claude")
	}
	if _, ok := first["opencode"]; !ok {
		t.Error("named json show has no opencode")
	}

	// Reveal shows the value and the status labels for empty/missing.
	setStdoutIsTerminal(t, true)
	stdout, stderr, code = run("mcp", ":show", "--reveal", "local")
	if code != 0 || stderr != "" {
		t.Fatalf("reveal local = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		"variable " + present + ": invented-set-value-3601",
		"variable " + empty + ": [DEFINED - UNSET]",
		"variable " + missing + ": [UNDEFINED - UNSET]",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("reveal output missing %q:\n%s", want, stdout)
		}
	}
	def = parseDefinition(t, definitionText(t, "en", stdout, "cli.mcp.show.claude"))
	args, _ = def["args"].([]any)
	if args[0] != "${TRAMA_LOOM}/x" {
		t.Errorf("reveal definition changed TRAMA_LOOM: %v", args[0])
	}
	if args[1] != "--p=invented-set-value-3601" || args[2] != "--e="+empty+" [DEFINED - UNSET]" || args[3] != "--m="+missing+" [UNDEFINED - UNSET]" {
		t.Errorf("reveal args = %#v", args)
	}
	envMap, _ = def["env"].(map[string]any)
	if envMap["P"] != "invented-set-value-3601" {
		t.Errorf("reveal env = %#v", envMap)
	}
}

func TestPln0036RevealEscapesControlAndFormatCharacters(t *testing.T) {
	const ctrl = "TRAMA_TEST_PLN0036_CTRL"
	rawValue := "x\x1b\n\t\x7f\u009b\u202e&<>y"
	t.Setenv(ctrl, rawValue)
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const litArg = "sk-invented-literal-3609-\u009b\u202e&<>"
	const litJSON = `"--lit=sk-invented-literal-3609-\u009b\u202e&<>"`
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json", localShowServer(
		`,"args":["--v=${`+ctrl+`}",`+litJSON+`]`, `,"env":{"V":"${`+ctrl+`}"}`))

	setStdoutIsTerminal(t, true)
	stdout, stderr, code := run("mcp", ":show", "--reveal", "srv")
	if code != 0 || stderr != "" {
		t.Fatalf("reveal = %q/%q/%d", stdout, stderr, code)
	}
	wantLine := "variable " + ctrl + ": x\\u001b\\n\\t\\u007f\\u009b\\u202e&<>y"
	if !strings.Contains(stdout, wantLine) {
		t.Errorf("variable line missing escaped value %q:\n%s", wantLine, stdout)
	}
	for _, raw := range []string{"\x1b", "\x7f", "\u009b", "\u202e"} {
		if strings.Contains(stdout, raw) {
			t.Errorf("output contains raw control/format character %q", raw)
		}
	}
	defText := definitionText(t, "en", stdout, "cli.mcp.show.claude")
	def := parseDefinition(t, defText)
	args, _ := def["args"].([]any)
	if len(args) != 2 || args[0] != "--v="+rawValue || args[1] != "--lit="+litArg {
		t.Errorf("definition args = %#v, want the decoded revealed value and literal", args)
	}
	if !strings.Contains(defText, `\u001b`) || !strings.Contains(defText, `\u009b`) || !strings.Contains(defText, `\u202e`) {
		t.Errorf("definition text lacks JSON escapes:\n%s", defText)
	}
	if !strings.Contains(defText, "&<>") || strings.Contains(defText, `\u003c`) {
		t.Errorf("definition did not keep &<> literal:\n%s", defText)
	}
	claudeText := strings.Split(stdout, i18n.T("en", "cli.mcp.show.claude", nil))[1]
	claudeText = strings.Split(claudeText, i18n.T("en", "cli.mcp.show.opencode", nil))[0]
	openCodeText := strings.Split(stdout, i18n.T("en", "cli.mcp.show.opencode", nil))[1]
	if !json.Valid([]byte(strings.TrimSpace(claudeText))) {
		t.Errorf("Claude translation is not valid JSON:\n%s", claudeText)
	}
	if !json.Valid([]byte(strings.TrimSpace(openCodeText))) {
		t.Errorf("OpenCode translation is not valid JSON:\n%s", openCodeText)
	}
	if !strings.Contains(claudeText, "${"+ctrl+"}") || !strings.Contains(openCodeText, "{env:"+ctrl+"}") {
		t.Errorf("revealed translations lost references:\n%s\n%s", claudeText, openCodeText)
	}
	for _, text := range []string{claudeText, openCodeText} {
		for _, forbidden := range []string{
			rawValue, `x\u001b`, "[DEFINED - SET]", "[DEFINED - UNSET]", "[UNDEFINED - UNSET]",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("translation contains %q:\n%s", forbidden, text)
			}
		}
		if !strings.Contains(text, "sk-invented-literal-3609-") {
			t.Errorf("translation did not show literal secret:\n%s", text)
		}
		for _, escape := range []string{`\u009b`, `\u202e`} {
			if !strings.Contains(text, escape) {
				t.Errorf("translation lacks JSON escape %s:\n%s", escape, text)
			}
		}
		for _, raw := range []string{"\u009b", "\u202e"} {
			if strings.Contains(text, raw) {
				t.Errorf("translation contains raw control/format character %q:\n%s", raw, text)
			}
		}
		if !strings.Contains(text, "&<>") || strings.Contains(text, `\u003c`) {
			t.Errorf("translation escaping of &<> is wrong:\n%s", text)
		}
	}
}

func TestPln0036RevealTextTranslationsKeepReferences(t *testing.T) {
	const present = "TRAMA_TEST_PLN0036_TEXT_SET"
	const empty = "TRAMA_TEST_PLN0036_TEXT_EMPTY"
	const missing = "TRAMA_TEST_PLN0036_TEXT_UNDEFINED"
	const value = "invented-text-value-3610"
	const secret = "sk-invented-literal-text-3610"
	const literal = secret + "-\u009b\u202e&<>"
	t.Setenv(present, value)
	t.Setenv(empty, "")
	if _, ok := os.LookupEnv(missing); ok {
		t.Skip("test variable is already defined in the environment")
	}
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	litJSON, err := json.Marshal("--lit=" + literal)
	if err != nil {
		t.Fatal(err)
	}
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json", localShowServer(
		`,"args":["--p=${`+present+`}","--e=${`+empty+`}","--m=${`+missing+`}",`+string(litJSON)+`]`,
		`,"env":{"P":"${`+present+`}","E":"${`+empty+`}","M":"${`+missing+`}"}`))

	setStdoutIsTerminal(t, true)
	stdout, stderr, code := run("mcp", ":show", "--reveal", "srv")
	if code != 0 || stderr != "" {
		t.Fatalf("reveal = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "variable "+present+": "+value) {
		t.Errorf("reveal output missing variable value:\n%s", stdout)
	}
	claudeText := strings.Split(stdout, i18n.T("en", "cli.mcp.show.claude", nil))[1]
	claudeText = strings.Split(claudeText, i18n.T("en", "cli.mcp.show.opencode", nil))[0]
	openCodeText := strings.Split(stdout, i18n.T("en", "cli.mcp.show.opencode", nil))[1]
	if !json.Valid([]byte(strings.TrimSpace(claudeText))) {
		t.Errorf("Claude translation is not valid JSON:\n%s", claudeText)
	}
	if !json.Valid([]byte(strings.TrimSpace(openCodeText))) {
		t.Errorf("OpenCode translation is not valid JSON:\n%s", openCodeText)
	}
	for _, name := range []string{present, empty, missing} {
		if !strings.Contains(claudeText, "${"+name+"}") {
			t.Errorf("Claude translation lost reference %s:\n%s", name, claudeText)
		}
		if !strings.Contains(openCodeText, "{env:"+name+"}") {
			t.Errorf("OpenCode translation lost reference %s:\n%s", name, openCodeText)
		}
	}
	for _, text := range []string{claudeText, openCodeText} {
		for _, forbidden := range []string{
			value, "[DEFINED - SET]", "[DEFINED - UNSET]", "[UNDEFINED - UNSET]",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("translation contains %q:\n%s", forbidden, text)
			}
		}
		if !strings.Contains(text, secret) {
			t.Errorf("translation did not show literal secret:\n%s", text)
		}
		for _, escape := range []string{`\u009b`, `\u202e`} {
			if !strings.Contains(text, escape) {
				t.Errorf("translation lacks JSON escape %s:\n%s", escape, text)
			}
		}
		for _, raw := range []string{"\u009b", "\u202e"} {
			if strings.Contains(text, raw) {
				t.Errorf("translation contains raw control/format character %q:\n%s", raw, text)
			}
		}
		if !strings.Contains(text, "&<>") || strings.Contains(text, `\u003c`) {
			t.Errorf("translation escaping of &<> is wrong:\n%s", text)
		}
	}
}

func TestPln0036RevealSinglePassAndTerminalEscaper(t *testing.T) {
	const nameVar = "TRAMA_TEST_PLN0036_OTHER_REF"
	const other = "TRAMA_TEST_PLN0036_OTHER"
	t.Setenv(nameVar, "prefix-${"+other+"}-suffix")
	t.Setenv(other, "invented-expanded-other-3602")
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
		localShowServer(`,"args":["--v=${`+nameVar+`}"]`, ""))
	setStdoutIsTerminal(t, true)
	stdout, stderr, code := run("mcp", ":show", "--reveal", "srv")
	if code != 0 || stderr != "" {
		t.Fatalf("reveal = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "prefix-${"+other+"}-suffix") {
		t.Errorf("value with ${OTHER} was not shown literally:\n%s", stdout)
	}
	if strings.Contains(stdout, "invented-expanded-other-3602") {
		t.Errorf("single-pass substitution expanded ${OTHER}:\n%s", stdout)
	}
	def := parseDefinition(t, definitionText(t, "en", stdout, "cli.mcp.show.claude"))
	args, _ := def["args"].([]any)
	if args[0] != "--v=prefix-${"+other+"}-suffix" {
		t.Errorf("definition arg = %v", args[0])
	}
	if got := escapeTerminalValue("a\xffb\x00c"); got != "a\\xffb\\u0000c" {
		t.Errorf("escapeTerminalValue = %q", got)
	}
}

func TestPln0036RevealMaskLiteralAndNoLeaks(t *testing.T) {
	const secret = "sk-invented-3603"
	const varName = "TRAMA_TEST_PLN0036_SECRETVAR"
	const value = "invented-value-3603"
	t.Setenv(varName, value)
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
		localShowServer(`,"args":["--token","`+secret+`","--v=${`+varName+`}"]`, ""))

	for _, args := range [][]string{{"mcp", ":show", "srv"}, {"--json", "mcp", ":show", "srv"}, {"mcp", ":show", "--knowledge", "main", "srv"}} {
		stdout, stderr, code := run(args...)
		if code != 0 {
			t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
		}
		if strings.Contains(stdout+stderr, secret) || strings.Contains(stdout+stderr, value) {
			t.Errorf("%v leaked a value: %q/%q", args, stdout, stderr)
		}
		if !strings.Contains(stdout, "***") {
			t.Errorf("%v has no *** mask:\n%s", args, stdout)
		}
	}

	setStdoutIsTerminal(t, true)
	stdout, stderr, code := run("mcp", ":show", "--reveal", "srv")
	if code != 0 || stderr != "" {
		t.Fatalf("reveal = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, secret) || !strings.Contains(stdout, value) {
		t.Errorf("reveal did not show the literal and value:\n%s", stdout)
	}
	if strings.Contains(stdout, "***") {
		t.Errorf("reveal kept the mask:\n%s", stdout)
	}
	// JSON never reveals.
	stdout, stderr, code = run("--json", "mcp", ":show", "--reveal", "srv")
	if code != 2 || stderr != "" {
		t.Fatalf("json reveal = %q/%q/%d, want exit 2", stdout, stderr, code)
	}
	if strings.Contains(stdout, secret) || strings.Contains(stdout, value) {
		t.Errorf("json reveal leaked a value:\n%s", stdout)
	}
}

func TestPln0036RejectsRevealAndConflicts(t *testing.T) {
	base := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, base)
	const varName = "TRAMA_TEST_PLN0036_REJECT"
	const value = "invented-reject-value-3604"
	t.Setenv(varName, value)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
		localShowServer(`,"args":["--v=${`+varName+`}"]`, ""))
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad.json", `{"format":"cherenkov-1"`)

	notTerminal := i18n.T("en", "error.mcp.reveal.not_terminal", nil)
	jsonReveal := i18n.T("en", "error.mcp.reveal.json", nil)

	// Conflict pairs use the same key with the modifier names as params.
	conflictCases := []struct {
		name  string
		args  []string
		first string
		last  string
	}{
		{"main knowledge", []string{"mcp", ":show", "--main", "--knowledge", "main"}, "--main", "--knowledge"},
		{"hide reveal", []string{"mcp", ":show", "--hide", "--reveal"}, "--hide", "--reveal"},
	}
	for _, tc := range conflictCases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := run(append([]string{"--json"}, tc.args...)...)
			if code != 2 || stderr != "" {
				t.Fatalf("conflict = %q/%q/%d, want 2", stdout, stderr, code)
			}
			var envelope struct {
				OK    bool `json:"ok"`
				Error *struct {
					Code    string            `json:"code"`
					Params  map[string]string `json:"params"`
					Message string            `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatal(err)
			}
			params := map[string]string{"first": tc.first, "second": tc.last}
			if envelope.OK || envelope.Error == nil || envelope.Error.Code != failure.CodeCLIFlagConflict ||
				envelope.Error.Message != i18n.T("en", "error.cli.flag_conflict_pair", params) ||
				envelope.Error.Params["first"] != tc.first || envelope.Error.Params["second"] != tc.last {
				t.Errorf("conflict envelope = %+v, params %+v", envelope.Error, params)
			}
		})
	}
	// A boolean with =false does not count as a conflict.
	stdout, stderr, code := run("--json", "mcp", ":show", "--hide=false", "--reveal")
	if code != 2 || stderr != "" {
		t.Fatalf("hide=false reveal = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, failure.CodeMCPReveal) || !strings.Contains(stdout, jsonReveal) {
		t.Errorf("hide=false reveal = %s, want E_MCP_REVEAL json message", stdout)
	}
	// Conflicts come before the reveal rejection.
	stdout, stderr, code = run("mcp", ":show", "--main", "--knowledge", "main", "--reveal")
	if code != 2 || !strings.Contains(stderr, i18n.T("en", "error.cli.flag_conflict_pair", map[string]string{"first": "--main", "second": "--knowledge"})) {
		t.Errorf("conflict order = %q/%q/%d", stdout, stderr, code)
	}
	// Reveal rejection comes before opening the project or reading variables.
	outside := t.TempDir()
	t.Chdir(outside)
	stdout, stderr, code = run("mcp", ":show", "--reveal", "srv")
	if code != 2 || stdout != "" || !strings.Contains(stderr, notTerminal) {
		t.Fatalf("outside reveal = %q/%q/%d, want not-terminal rejection", stdout, stderr, code)
	}
	t.Chdir(root)

	// --json rejects reveal with its own message and no value.
	stdout, stderr, code = run("--json", "mcp", ":show", "--reveal", "srv")
	if code != 2 || stderr != "" {
		t.Fatalf("json reveal = %q/%q/%d", stdout, stderr, code)
	}
	var envErr struct {
		OK    bool `json:"ok"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envErr); err != nil {
		t.Fatal(err)
	}
	if envErr.OK || envErr.Error == nil || envErr.Error.Code != failure.CodeMCPReveal || envErr.Error.Message != jsonReveal {
		t.Errorf("json reveal error = %+v", envErr.Error)
	}
	if strings.Contains(stdout+stderr, value) {
		t.Errorf("json reveal leaked value")
	}

	// The real terminal check rejects a bytes.Buffer.
	stdout, stderr, code = run("mcp", ":show", "--reveal", "srv")
	if code != 2 || stdout != "" || !strings.Contains(stderr, notTerminal) {
		t.Fatalf("buffer reveal = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, value) {
		t.Errorf("buffer reveal leaked value")
	}

	// The real terminal check rejects a regular file.
	fileOut, err := os.CreateTemp(t.TempDir(), "trama-out-")
	if err != nil {
		t.Fatal(err)
	}
	var fileStderr bytes.Buffer
	code = runWithPolicy([]string{"mcp", ":show", "--reveal", "srv"}, base, fileOut, &fileStderr, urlnorm.Policy{AllowFile: true})
	if _, err := fileOut.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	fileData, _ := io.ReadAll(fileOut)
	_ = fileOut.Close()
	if code != 2 || len(fileData) != 0 || !strings.Contains(fileStderr.String(), notTerminal) {
		t.Fatalf("file reveal = %q/%q/%d", fileData, fileStderr.String(), code)
	}
	if strings.Contains(string(fileData)+fileStderr.String(), value) {
		t.Errorf("file reveal leaked value")
	}

	// /dev/null is not a terminal either.
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	var nullErr bytes.Buffer
	code = runWithPolicy([]string{"mcp", ":show", "--reveal", "srv"}, base, devNull, &nullErr, urlnorm.Policy{AllowFile: true})
	_ = devNull.Close()
	if code != 2 || !strings.Contains(nullErr.String(), notTerminal) {
		t.Errorf("devnull reveal = %q/%d", nullErr.String(), code)
	}

	// Same exit code as the non-terminal refusal of mcp :remove.
	setCLIStdin(t, false, "")
	_, stderr, removeCode := run("mcp", ":remove", "srv")
	if removeCode != code {
		t.Errorf("reveal exit %d, remove no-terminal exit %d", code, removeCode)
	}
}

func TestPln0036FiltersLayerOrderEmptyAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	for _, layer := range []string{"alpha", "beta", "empty"} {
		writeCLIFile(t, loom, "knowledge/"+layer+"/knowledge.json",
			`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	}
	writeCLIFile(t, loom, "knowledge/main/mcp/z-main.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	writeCLIFile(t, loom, "knowledge/main/mcp/a-main.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/a"}`)
	writeCLIFile(t, loom, "knowledge/alpha/mcp/alpha-srv.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	writeCLIFile(t, loom, "knowledge/beta/mcp/z-main.json", `{"format":"cherenkov-1","type":"local","command":"npx","env":{"V":"${V}"}}`)
	writeCLIFile(t, loom, "knowledge/beta/mcp/shared.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/shared"}`)
	writeCLIFile(t, loom, "knowledge/main/mcp/shared.json", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/shared"}`)

	// Without a name: main first, then alphabetical, layers without servers omitted, servers sorted.
	stdout, stderr, code := run("mcp", ":show")
	if code != 0 || stderr != "" {
		t.Fatalf("show all = %q/%q/%d", stdout, stderr, code)
	}
	header := func(layer string) string {
		return i18n.T("en", "cli.mcp.show.layer", map[string]string{"layer": layer})
	}
	for _, layer := range []string{"main", "alpha", "beta"} {
		if !strings.Contains(stdout, header(layer)) {
			t.Errorf("missing layer header for %s:\n%s", layer, stdout)
		}
	}
	if strings.Contains(stdout, header("empty")) {
		t.Errorf("layer without servers was not omitted:\n%s", stdout)
	}
	mainPos, alphaPos, betaPos := strings.Index(stdout, header("main")), strings.Index(stdout, header("alpha")), strings.Index(stdout, header("beta"))
	if !(mainPos < alphaPos && alphaPos < betaPos) {
		t.Errorf("layer order wrong: main=%d alpha=%d beta=%d", mainPos, alphaPos, betaPos)
	}
	if aPos, zPos := strings.Index(stdout, "a-main"), strings.Index(stdout, "z-main"); !(aPos >= 0 && zPos >= 0 && aPos < zPos) {
		t.Errorf("servers not sorted by name within layer: a=%d z=%d", aPos, zPos)
	}

	// Filters.
	stdout, stderr, code = run("mcp", ":show", "--main")
	if code != 0 || stderr != "" {
		t.Fatalf("--main = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "a-main") || strings.Contains(stdout, "alpha-srv") || !strings.Contains(stdout, "layer main") && !strings.Contains(stdout, header("main")) {
		t.Errorf("--main output wrong:\n%s", stdout)
	}
	if strings.Contains(stdout, header("alpha")) || strings.Contains(stdout, header("beta")) {
		t.Errorf("--main included other layers:\n%s", stdout)
	}
	stdout, stderr, code = run("mcp", ":show", "--knowledge", "beta")
	if code != 0 || stderr != "" {
		t.Fatalf("--knowledge beta = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, header("beta")) || !strings.Contains(stdout, "shared") || strings.Contains(stdout, "alpha-srv") {
		t.Errorf("--knowledge beta output wrong:\n%s", stdout)
	}

	// Same name in two layers: both, with translations.
	stdout, stderr, code = run("mcp", ":show", "shared")
	if code != 0 || stderr != "" {
		t.Fatalf("show shared = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "knowledge/main/mcp/shared.json") || !strings.Contains(stdout, "knowledge/beta/mcp/shared.json") {
		t.Errorf("show shared did not list both layers:\n%s", stdout)
	}
	if !strings.Contains(stdout, i18n.T("en", "cli.mcp.show.claude", nil)) || !strings.Contains(stdout, i18n.T("en", "cli.mcp.show.opencode", nil)) {
		t.Errorf("show with name has no translations:\n%s", stdout)
	}
	stdout, stderr, code = run("mcp", ":show", "--knowledge", "main", "shared")
	if code != 0 || stderr != "" {
		t.Fatalf("filtered show shared = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "knowledge/main/mcp/shared.json") || strings.Contains(stdout, "knowledge/beta/mcp/shared.json") {
		t.Errorf("filtered show shared wrong:\n%s", stdout)
	}
	if _, stderr, code := run("mcp", ":show", "--main", "shared"); code != 0 || !strings.Contains(stdout, "") {
		_ = stderr
	}

	// Unknown layer and unknown name.
	stdout, stderr, code = run("--json", "mcp", ":show", "--knowledge", "nope")
	if code != 1 || stderr != "" || !strings.Contains(stdout, failure.CodeKnowledgeUnknown) {
		t.Errorf("unknown layer = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("mcp", ":show", "--knowledge", "nope")
	unknownLayerMsg := i18n.T("en", "error.knowledge.missing", map[string]string{"knowledge": "nope"})
	if code != 1 || stdout != "" || !strings.Contains(stderr, unknownLayerMsg) ||
		strings.Contains(stderr, "repository") || strings.Contains(stderr, "referenced by") {
		t.Errorf("unknown layer text = %q/%q/%d, want layer message without repository", stdout, stderr, code)
	}
	stdout, stderr, code = run("--json", "mcp", ":show", "--knowledge", "alpha", "shared")
	if code != 1 || stderr != "" || !strings.Contains(stdout, failure.CodeMCPUnknown) {
		t.Errorf("name not in layer = %q/%q/%d", stdout, stderr, code)
	}

	// Empty results: message and exit 0, JSON servers [].
	stdout, stderr, code = run("mcp", ":show", "--knowledge", "empty")
	if code != 0 || stderr != "" || !strings.Contains(stdout, i18n.T("en", "cli.mcp.show.empty_layer", map[string]string{"layer": "empty"})) {
		t.Errorf("empty layer = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("--json", "mcp", ":show", "--knowledge", "empty")
	if code != 0 || stderr != "" {
		t.Fatalf("json empty layer = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"servers":[]`) {
		t.Errorf("json empty servers = %s", stdout)
	}

	// Fresh project with no servers at all.
	_, root2, run2 := newCLIMCPProject(t, v2CLIEnv(t))
	_ = root2
	stdout, stderr, code = run2("mcp", ":show")
	if code != 0 || stderr != "" || !strings.Contains(stdout, i18n.T("en", "cli.mcp.list.empty", nil)) {
		t.Errorf("empty loom = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run2("--json", "mcp", ":show")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"servers":[]`) {
		t.Errorf("empty loom json = %q/%q/%d", stdout, stderr, code)
	}
}

func TestPln0036DamagedInvalidLinkAndFolderInListing(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	writeCLIFile(t, loom, "knowledge/main/mcp/good.json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	writeCLIFile(t, loom, "knowledge/main/mcp/bad.json", `{"format":"cherenkov-1","type":"local"`)
	writeCLIFile(t, loom, "knowledge/main/mcp/bad..json", `{"format":"cherenkov-1","type":"local","command":"npx"}`)
	if err := os.MkdirAll(filepath.Join(loom, "knowledge", "main", "mcp", "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	const outsideCommand = "outside-command-leak-3605"
	if err := os.WriteFile(outside, []byte(`{"format":"cherenkov-1","type":"local","command":"`+outsideCommand+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(loom, "knowledge", "main", "mcp", "link.json")
	linked := os.Symlink(outside, linkPath) == nil

	stdout, stderr, code := run("mcp", ":show")
	if code != 0 || stderr != "" {
		t.Fatalf("show damaged = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{"good", "bad", "bad.", "folder", i18n.T("en", "cli.mcp.show.invalid", map[string]string{"reason": "not a regular file"}), i18n.T("en", "cli.mcp.show.invalid", map[string]string{"reason": "invalid server name"})} {
		if !strings.Contains(stdout, want) {
			t.Errorf("listing missing %q:\n%s", want, stdout)
		}
	}
	if linked && !strings.Contains(stdout, "link") {
		t.Errorf("listing missing link entry:\n%s", stdout)
	}
	if strings.Contains(stdout, outsideCommand) {
		t.Errorf("listing followed a link:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "mcp", ":show")
	if code != 0 || stderr != "" {
		t.Fatalf("json damaged = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Servers []map[string]any `json:"servers"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || len(envelope.Data.Servers) < 4 {
		t.Fatalf("json damaged servers = %+v", envelope.Data.Servers)
	}
	sawGood := false
	for _, server := range envelope.Data.Servers {
		if server["name"] == "" {
			t.Errorf("damaged server has no name: %#v", server)
		}
		if server["name"] == "good" {
			sawGood = true
			if server["valid"] != true {
				t.Errorf("good server = %#v", server)
			}
			continue
		}
		if server["valid"] != false || server["reason"] == "" {
			t.Errorf("damaged server = %#v", server)
		}
		if _, ok := server["definition"]; ok {
			t.Errorf("damaged server included definition: %#v", server)
		}
	}
	if !sawGood {
		t.Error("good server missing from JSON")
	}
	if strings.Contains(stdout, outsideCommand) {
		t.Errorf("json listing followed a link:\n%s", stdout)
	}

	// Link and folder are refused when shown by name too.
	if linked {
		stdout, stderr, code = run("mcp", ":show", "link")
		if code != 0 || stderr != "" || !strings.Contains(stdout, "not a regular file") || strings.Contains(stdout, outsideCommand) {
			t.Errorf("show link = %q/%q/%d", stdout, stderr, code)
		}
	}
	stdout, stderr, code = run("mcp", ":show", "folder")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "not a regular file") {
		t.Errorf("show folder = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("--json", "mcp", ":show", "missing")
	if code != 1 || !strings.Contains(stdout, failure.CodeMCPUnknown) {
		t.Errorf("show missing = %q/%q/%d", stdout, stderr, code)
	}
}
