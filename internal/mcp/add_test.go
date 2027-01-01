package mcp

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func requireAddCode(t *testing.T, err error, code string) *failure.Error {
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

func parseAdd(t *testing.T, input string, opts AddParseOptions) AddResult {
	t.Helper()
	raw, err := NormalizeInput([]byte(input))
	if err != nil {
		t.Fatalf("NormalizeInput: %v", err)
	}
	prepared, err := PrepareInput(raw, false, nil)
	if err != nil {
		t.Fatalf("PrepareInput: %v", err)
	}
	result, err := ParseAdd(prepared, opts)
	if err != nil {
		t.Fatalf("ParseAdd: %v", err)
	}
	return result
}

func TestNormalizeInputEncodings(t *testing.T) {
	body := "{\r\n  \"mcpServers\": {}\r\n}"
	for name, raw := range map[string][]byte{
		"utf8":     append([]byte{0xEF, 0xBB, 0xBF}, []byte(body)...),
		"plain cr": []byte(strings.ReplaceAll(body, "\r\n", "\r")),
		"utf16 le": utf16Bytes(body, false),
		"utf16 be": utf16Bytes(body, true),
	} {
		got, err := NormalizeInput(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := strings.ReplaceAll(body, "\r\n", "\n")
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if _, err := NormalizeInput([]byte{0xff, 0xfe, 0x41}); err == nil {
		t.Error("odd utf16 accepted")
	}
	if _, err := NormalizeInput([]byte{0xc3, 0x28}); err == nil {
		t.Error("invalid utf8 accepted")
	} else {
		requireAddCode(t, err, failure.CodeMCPInput)
	}
	big := make([]byte, MaxInputSize+1)
	if _, err := NormalizeInput(big); err == nil {
		t.Error("oversized input accepted")
	}
}

func utf16Bytes(text string, bigEndian bool) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 0, 2+len(units)*2)
	if bigEndian {
		out = append(out, 0xFE, 0xFF)
	} else {
		out = append(out, 0xFF, 0xFE)
	}
	buf := make([]byte, 2)
	for _, unit := range units {
		if bigEndian {
			binary.BigEndian.PutUint16(buf, unit)
		} else {
			binary.LittleEndian.PutUint16(buf, unit)
		}
		out = append(out, buf...)
	}
	return out
}

func TestReadTerminalHeuristicsLeaveRest(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantRead string
		wantRest string
	}{
		{
			name:     "fence",
			input:    "```json\n{\"mcpServers\": {}}\n```\nleftover\n",
			wantRead: "```json\n{\"mcpServers\": {}}\n```",
			wantRest: "leftover\n",
		},
		{
			name:     "brace object",
			input:    "{\n  \"mcpServers\": {\n    \"a\": {\"command\": \"npx\"}\n  }\n}\nafter\n",
			wantRead: "{\n  \"mcpServers\": {\n    \"a\": {\"command\": \"npx\"}\n  }\n}",
			wantRest: "after\n",
		},
		{
			name:     "fragment trailing comma then blank",
			input:    "\"a\": {\"command\": \"npx\"},\n\nnext\n",
			wantRead: "\"a\": {\"command\": \"npx\"},",
			wantRest: "next\n",
		},
		{
			name:     "fragment several entries",
			input:    "\"a\": {\"command\": \"npx\"},\n\"b\": {\"url\": \"https://x\"}\nrest\n",
			wantRead: "\"a\": {\"command\": \"npx\"},\n\"b\": {\"url\": \"https://x\"}",
			wantRest: "rest\n",
		},
		{
			name:     "anything else reads to EOF",
			input:    "not json\nmore\n",
			wantRead: "not json\nmore",
			wantRest: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader(tc.input)
			raw, err := ReadAllInput(r, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(raw); got != tc.wantRead {
				t.Errorf("read = %q, want %q", got, tc.wantRead)
			}
			rest, _ := io.ReadAll(r)
			if got := string(rest); got != tc.wantRest {
				t.Errorf("rest = %q, want %q", got, tc.wantRest)
			}
		})
	}
}

func TestMarkdownBlocksAndSelection(t *testing.T) {
	markdown := "# README\n\n```json\n{\"mcpServers\": {\"a\": {\"command\": \"npx\"}}}\n```\n\ntext\n\n```\n// comment\n{\n  \"mcpServers\": {\n    \"b\": {\"url\": \"https://example.com/mcp\"},\n  },\n}\n```\n"
	raw, err := NormalizeInput([]byte(markdown))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareInput(raw, false, nil); err == nil {
		t.Fatal("multiple blocks accepted without terminal")
	} else {
		ferr := requireAddCode(t, err, failure.CodeMCPInput)
		if ferr.Key != "error.mcp.input.multiple_blocks" {
			t.Errorf("key = %s", ferr.Key)
		}
	}
	var choices []BlockChoice
	prepared, err := PrepareInput(raw, true, func(items []BlockChoice) (int, error) {
		choices = items
		return 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 2 || choices[0].Line != 3 || choices[1].Line != 9 {
		t.Fatalf("choices = %+v", choices)
	}
	if len(choices[0].Names) != 1 || choices[0].Names[0] != "a" {
		t.Errorf("first names = %v", choices[0].Names)
	}
	result, err := ParseAdd(prepared, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Servers) != 1 || result.Servers[0].Name != "b" {
		t.Errorf("selected = %+v", result.Servers)
	}
	if result.Servers[0].Def.URL != "https://example.com/mcp" {
		t.Errorf("url = %q", result.Servers[0].Def.URL)
	}
}

func TestFormsAndDetectedNames(t *testing.T) {
	cases := []struct {
		name string
		in   string
		opts AddParseOptions
		form string
	}{
		{"mcpServers", `{"$schema":"x","mcpServers":{"a":{"command":"npx"}}}`, AddParseOptions{}, "mcpServers"},
		{"servers", `{"servers":{"a":{"command":"npx"}}}`, AddParseOptions{}, "servers"},
		{"mcp v1", `{"mcp":{"a":{"type":"local","command":["npx"]}}}`, AddParseOptions{}, "mcp"},
		{"mcp v2", `{"mcp":{"servers":{"a":{"type":"remote","url":"https://x"}}}}`, AddParseOptions{}, "mcp.servers"},
		{"fragment", `"a": {"command": "npx"}`, AddParseOptions{}, "fragment"},
		{"fragment map", `{"a": {"command": "npx"}}`, AddParseOptions{}, "fragment"},
		{"fragment container", `"mcpServers": {"a": {"command": "npx"}}`, AddParseOptions{}, "fragment"},
		{"single", `{"command":"npx","args":["-y","x"]}`, AddParseOptions{Name: "srv"}, "single"},
		{"single url", `{"url":"https://x"}`, AddParseOptions{Name: "srv"}, "single"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseAdd(t, tc.in, tc.opts)
			if result.Form != tc.form {
				t.Errorf("form = %q, want %q", result.Form, tc.form)
			}
			if len(result.Servers) != 1 {
				t.Fatalf("servers = %+v", result.Servers)
			}
		})
	}
}

func TestFormRejections(t *testing.T) {
	cases := []struct {
		name string
		in   string
		code string
		key  string
	}{
		{"unknown root key", `{"mcpServers":{"a":{"command":"npx"}},"inputs":["x"]}`, failure.CodeMCPForm, "error.mcp.form.unknown_key"},
		{"server.json packages without derived name", `{"name":"x","packages":[{"registry":"npm"}]}`, failure.CodeMCPName, "error.mcp.serverjson.name_required"},
		{"server.json remotes without name", `{"remotes":[{"type":"streamable-http","url":"https://x"}]}`, failure.CodeMCPName, "error.mcp.serverjson.name_required"},
		{"toml", `command = "npx"`, failure.CodeMCPForm, "error.mcp.form.unsupported"},
		{"command line", `npx -y server`, failure.CodeMCPForm, "error.mcp.form.unsupported"},
		{"duplicate key", `{"mcpServers":{"a":{"command":"npx","command":"yarn"}}}`, failure.CodeMCPForm, "error.mcp.form.duplicate_key"},
		{"single without name", `{"command":"npx"}`, failure.CodeMCPName, "error.mcp.name.required"},
		{"name with several", `{"mcpServers":{"a":{"command":"npx"},"b":{"command":"yarn"}}}`, failure.CodeMCPName, "error.mcp.name.multiple"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prepared, err := PrepareInput([]byte(tc.in), false, nil)
			opts := AddParseOptions{}
			if tc.name == "name with several" {
				opts.Name = "x"
			}
			if err == nil {
				_, err = ParseAdd(prepared, opts)
			}
			ferr := requireAddCode(t, err, tc.code)
			if ferr.Key != tc.key {
				t.Errorf("key = %q, want %q", ferr.Key, tc.key)
			}
		})
	}
	// --name replaces the only server's name.
	result := parseAdd(t, `{"mcpServers":{"old":{"command":"npx"}}}`, AddParseOptions{Name: "new"})
	if len(result.Servers) != 1 || result.Servers[0].Name != "new" {
		t.Errorf("servers = %+v", result.Servers)
	}
}

func TestFieldRejectionsNameServerAndField(t *testing.T) {
	const secret = "invented-secret-value-7731"
	cases := []struct {
		name   string
		in     string
		code   string
		key    string
		server string
		field  string
	}{
		{"cwd", `{"mcpServers":{"srv":{"command":"npx","cwd":"/tmp"}}}`, failure.CodeMCPField, "error.mcp.field.cwd", "srv", ""},
		{"headersHelper", `{"mcpServers":{"srv":{"url":"https://x","headersHelper":"x"}}}`, failure.CodeMCPField, "error.mcp.field.unsupported", "srv", "headersHelper"},
		{"envFile", `{"mcpServers":{"srv":{"command":"npx","envFile":"x"}}}`, failure.CodeMCPField, "error.mcp.field.unsupported", "srv", "envFile"},
		{"inputs", `{"mcpServers":{"srv":{"command":"npx","inputs":[]}}}`, failure.CodeMCPField, "error.mcp.field.unsupported", "srv", "inputs"},
		{"input placeholder", `{"mcpServers":{"srv":{"command":"npx","args":["--x=${input:foo}"]}}}`, failure.CodeMCPField, "error.mcp.field.input", "srv", "args"},
		{"type sse", `{"mcpServers":{"srv":{"type":"sse","url":"https://x"}}}`, failure.CodeMCPField, "error.mcp.field.sse", "srv", ""},
		{"type ws", `{"mcpServers":{"srv":{"type":"ws","url":"https://x"}}}`, failure.CodeMCPField, "error.mcp.field.ws", "srv", ""},
		{"url ws", `{"mcpServers":{"srv":{"url":"ws://x"}}}`, failure.CodeMCPField, "error.mcp.field.ws", "srv", ""},
		{"url wss", `{"mcpServers":{"srv":{"url":"wss://x"}}}`, failure.CodeMCPField, "error.mcp.field.ws", "srv", ""},
		{"unknown field", `{"mcpServers":{"srv":{"command":"npx","weird":1}}}`, failure.CodeMCPField, "error.mcp.field.unsupported", "srv", "weird"},
		{"null field", `{"mcpServers":{"srv":{"command":"npx","args":null}}}`, failure.CodeMCPField, "error.mcp.field.null", "srv", "args"},
		{"null nested", `{"mcpServers":{"srv":{"command":"npx","env":{"A":null}}}}`, failure.CodeMCPField, "error.mcp.field.null", "srv", "env"},
		{"both", `{"mcpServers":{"srv":{"command":"npx","url":"https://x"}}}`, failure.CodeMCPField, "error.mcp.field.both", "srv", ""},
		{"none", `{"mcpServers":{"srv":{"type":"local"}}}`, failure.CodeMCPField, "error.mcp.field.none", "srv", ""},
		{"command list args", `{"mcp":{"srv":{"command":["npx"],"args":["x"]}}}`, failure.CodeMCPField, "error.mcp.field.conflict", "srv", ""},
		{"env and environment", `{"mcp":{"srv":{"command":"npx","env":{"A":"b"},"environment":{"B":"c"}}}}`, failure.CodeMCPField, "error.mcp.field.conflict", "srv", ""},
		{"enabled disabled", `{"mcp":{"srv":{"command":["npx"],"enabled":true,"disabled":false}}}`, failure.CodeMCPField, "error.mcp.field.conflict", "srv", ""},
		{"type contradiction local url", `{"mcpServers":{"srv":{"type":"local","url":"https://x"}}}`, failure.CodeMCPField, "error.mcp.field.type", "srv", "type"},
		{"type contradiction remote command", `{"mcpServers":{"srv":{"type":"remote","command":"npx"}}}`, failure.CodeMCPField, "error.mcp.field.type", "srv", "type"},
		{"nested default", `{"mcpServers":{"srv":{"command":"npx","args":["--x=${A:-${B}}"]}}}`, failure.CodeMCPField, "error.mcp.field.nested_default", "srv", "args"},
		{"malformed ref", `{"mcpServers":{"srv":{"command":"npx","args":["--x=${bad-name}"]}}}`, failure.CodeMCPField, "error.mcp.field.reference", "srv", "args"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prepared := rawInput(t, tc.in)
			_, err := ParseAdd(prepared, AddParseOptions{})
			ferr := requireAddCode(t, err, tc.code)
			if ferr.Key != tc.key {
				t.Errorf("key = %q, want %q", ferr.Key, tc.key)
			}
			if tc.server != "" && ferr.Params["server"] != tc.server {
				t.Errorf("server = %q, want %q", ferr.Params["server"], tc.server)
			}
			if tc.field != "" && ferr.Params["field"] != tc.field {
				t.Errorf("field = %q, want %q", ferr.Params["field"], tc.field)
			}
		})
	}
	// No error repeats the secret in any param or key.
	token := "sk-" + "invented7731"
	prepared := rawInput(t, `{"mcpServers":{"srv":{"command":"`+token+`"}}}`)
	_, err := ParseAdd(prepared, AddParseOptions{})
	ferr := requireAddCode(t, err, failure.CodeMCPSecret)
	for _, value := range ferr.Params {
		if strings.Contains(value, token) || strings.Contains(value, secret) {
			t.Errorf("error parameter leaked the secret: %+v", ferr.Params)
		}
	}
}

func rawInput(t *testing.T, input string) []byte {
	t.Helper()
	b, err := PrepareInput([]byte(input), false, nil)
	if err != nil {
		t.Fatalf("PrepareInput(%s): %v", input, err)
	}
	return b
}

func TestCmdWrapperStripped(t *testing.T) {
	result := parseAdd(t, `{"mcpServers":{"a":{"command":"cmd","args":["/c","npx","-y","x"]},"b":{"command":["cmd","/c","pnpm","x"]}}}`, AddParseOptions{})
	for _, server := range result.Servers {
		if !server.CmdStripped {
			t.Errorf("%s: CmdStripped = false", server.Name)
		}
		if server.Def.Command != map[string]string{"a": "npx", "b": "pnpm"}[server.Name] {
			t.Errorf("%s command = %q", server.Name, server.Def.Command)
		}
	}
	if got := result.Servers[0].Def.Args; len(got) != 2 || got[0] != "-y" {
		t.Errorf("args = %v", got)
	}
}

func TestEnvAndHeaderConversion(t *testing.T) {
	result := parseAdd(t, `{
  "mcpServers": {
    "srv": {
      "command": "npx",
      "env": {
        "DB_HOST": "localhost",
        "EMPTY": "",
        "KEEP": "${KEEP}",
        "ENV": "${env:FOO}",
        "BRACE": "{env:BAR}",
        "PATH": "/bin",
        "SHARED": "x"
      }
    },
    "other": {
      "command": "npx",
      "args": ["${SHARED}"]
    }
  }
}`, AddParseOptions{})
	var srv Definition
	for _, server := range result.Servers {
		if server.Name == "srv" {
			srv = server.Def
		}
	}
	want := map[string]string{
		"DB_HOST": "${DB_HOST}",
		"EMPTY":   "${EMPTY}",
		"KEEP":    "${KEEP}",
		"ENV":     "${FOO}",
		"BRACE":   "${BAR}",
		"PATH":    "${SRV_PATH}",
		"SHARED":  "${SRV_SHARED}",
	}
	for key, value := range want {
		if srv.Env[key] != value {
			t.Errorf("env[%s] = %q, want %q", key, srv.Env[key], value)
		}
	}

	// Existing loom variable forces the server-prefixed name.
	prepared := rawInput(t, `{"mcpServers":{"srv":{"command":"npx","env":{"API":"x"}}}}`)
	parsed, err := ParseAdd(prepared, AddParseOptions{ExistingVars: []string{"API"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Servers[0].Def.Env["API"]; got != "${SRV_API}" {
		t.Errorf("collision env = %q", got)
	}

	headers := parseAdd(t, `{"mcpServers":{"srv":{"url":"https://x","headers":{
		"Authorization":"Bearer ${TOKEN}",
		"X-Ref":"${REF}",
		"X-Bearer":"bearer literal-value",
		"X-Full":"full value"
	}}}}`, AddParseOptions{})
	def := headers.Servers[0].Def
	if def.Headers["Authorization"] != "Bearer ${TOKEN}" || def.Headers["X-Ref"] != "${REF}" {
		t.Errorf("headers = %+v", def.Headers)
	}
	if def.Headers["X-Bearer"] != "Bearer ${SRV_X_BEARER}" {
		t.Errorf("bearer header = %q", def.Headers["X-Bearer"])
	}
	if def.Headers["X-Full"] != "${SRV_X_FULL}" {
		t.Errorf("full header = %q", def.Headers["X-Full"])
	}
	fullSeen := false
	for _, item := range headers.Servers[0].Vars {
		if item.Name == "SRV_X_FULL" {
			fullSeen = item.FullHeader
		}
		if item.Name == "SRV_X_BEARER" && item.FullHeader {
			t.Error("Bearer header marked as full header")
		}
	}
	if !fullSeen {
		t.Error("full header variable was not reported")
	}
}

func TestDefaultsSuggestions(t *testing.T) {
	result := parseAdd(t, `{
  "mcpServers": {
    "srv": {
      "command": "npx",
      "args": ["--host=${HOST:-localhost}", "--token=${API_TOKEN:-my-suggested-token}", "--x=${LONG:-`+strings.Repeat("a", 201)+`}", "--y=${BEARER:-Bearer abc}"],
      "env": {"DB_PASSWORD": "${DB_PASSWORD:-plainpass}", "USER_NAME": "${USER_NAME:-alice}"}
    }
  }
}`, AddParseOptions{})
	suggested := map[string]string{}
	for _, item := range result.Servers[0].Vars {
		suggested[item.Name] = item.Suggested
	}
	if suggested["HOST"] != "localhost" {
		t.Errorf("HOST suggested = %q", suggested["HOST"])
	}
	if suggested["USER_NAME"] != "alice" {
		t.Errorf("USER_NAME suggested = %q", suggested["USER_NAME"])
	}
	for _, hidden := range []string{"API_TOKEN", "LONG", "BEARER", "DB_PASSWORD"} {
		if suggested[hidden] != "" {
			t.Errorf("%s leaked a suggested value", hidden)
		}
	}
	def := result.Servers[0].Def
	data, err := Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"my-suggested-token", "plainpass", "alice", "localhost", "Bearer abc"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("marshaled definition stored a default value: %s", secret)
		}
	}
	if def.Args[0] != "--host=${HOST}" || def.Args[1] != "--token=${API_TOKEN}" {
		t.Errorf("args = %v", def.Args)
	}
}

func TestURLDefaultsHiddenInCredentialsAndQuery(t *testing.T) {
	result := parseAdd(t, `{"mcpServers":{"srv":{"url":"https://user:${PW:-secretpass}@example.com/mcp?token=${Q:-abc}"}}}`, AddParseOptions{})
	suggested := map[string]string{}
	for _, item := range result.Servers[0].Vars {
		suggested[item.Name] = item.Suggested
	}
	for _, name := range []string{"PW", "Q"} {
		if suggested[name] != "" {
			t.Errorf("%s suggested value should be hidden", name)
		}
	}
	def := result.Servers[0].Def
	if strings.Contains(def.URL, "secretpass") || strings.Contains(def.URL, "abc") {
		t.Errorf("url stored default: %q", def.URL)
	}
	if def.URL != "https://${SRV_USER}:${PW}@example.com/mcp?token=${Q}" {
		t.Errorf("url = %q", def.URL)
	}
}

func TestSecretRejectionsNoLeak(t *testing.T) {
	secret := "sk-" + "invented1234567890"
	cases := map[string]string{
		"command":     `{"mcpServers":{"srv":{"command":"run ` + secret + `"}}}`,
		"args":        `{"mcpServers":{"srv":{"command":"npx","args":["--key","` + secret + `"]}}}`,
		"url":         `{"mcpServers":{"srv":{"url":"https://x/mcp?key=` + secret + `"}}}`,
		"server name": `{"mcpServers":{"` + secret + `":{"command":"npx"}}}`,
		"env key":     `{"mcpServers":{"srv":{"command":"npx","env":{"` + secret + `":"x"}}}}`,
		"field name":  `{"mcpServers":{"srv":{"command":"npx","` + secret + `":"x"}}}`,
		"oauth":       `{"mcpServers":{"srv":{"url":"https://x","oauth":{"clientId":"` + secret + `"}}}}`,
		"connection":  `{"mcpServers":{"srv":{"command":"npx","args":["Server=x;Password=plainpass;"]}}}`,
		"json key":    `{"mcpServers":{"srv":{"command":"npx","args":["{\"api_key\":\"plainpass\"}"]}}}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			prepared := rawInput(t, input)
			_, err := ParseAdd(prepared, AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, "plainpass") {
					t.Errorf("error leaked secret: %+v", ferr.Params)
				}
			}
			if strings.Contains(ferr.Key, secret) {
				t.Error("key leaked secret")
			}
		})
	}
}

func TestOAuthAndOverridesByContainerAndShape(t *testing.T) {
	// OpenCode container: timeout is OpenCode, oauth false is allowed.
	open := parseAdd(t, `{"mcp":{"srv":{"type":"remote","url":"https://x","timeout":{"startup":1000},"enabled":false,"oauth":false}}}`, AddParseOptions{})
	def := open.Servers[0].Def
	if string(def.OpenCode["timeout"]) != `{"startup":1000}` {
		t.Errorf("opencode timeout = %s", def.OpenCode["timeout"])
	}
	if string(def.OpenCode["oauth"]) != "false" || string(def.OpenCode["enabled"]) != "false" {
		t.Errorf("opencode overrides = %+v", def.OpenCode)
	}
	if len(def.Claude) != 0 {
		t.Errorf("claude overrides = %+v", def.Claude)
	}
	// Claude container: timeout becomes claude.timeout.
	claude := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","timeout":30}}}`, AddParseOptions{})
	cdef := claude.Servers[0].Def
	if string(cdef.Claude["timeout"]) != "30" {
		t.Errorf("claude timeout = %s", cdef.Claude["timeout"])
	}
	// OpenCode shaped server inside mcpServers also counts as OpenCode.
	shape := parseAdd(t, `{"mcpServers":{"srv":{"command":["npx","x"],"environment":{"A":"b"},"oauth":{"clientId":"id","scope":"read"}}}}`, AddParseOptions{})
	sdef := shape.Servers[0].Def
	if len(sdef.OpenCode) == 0 && len(sdef.OAuth) == 0 {
		t.Errorf("opencode shape not detected: %+v", sdef)
	}
	if sdef.Env["A"] != "${A}" {
		t.Errorf("environment = %+v", sdef.Env)
	}
	// Common oauth in remote server.
	remote := parseAdd(t, `{"mcpServers":{"srv":{"url":"https://x","oauth":{"clientId":"id","scope":"read write","callbackPort":8080,"authServerMetadataUrl":"https://auth.example.com/meta"}}}}`, AddParseOptions{})
	if len(remote.Servers[0].Def.OAuth) == 0 {
		t.Error("common oauth not stored")
	}
	// Omitted oauth field in Claude is rejected.
	_, err := ParseAdd(rawInput(t, `{"mcpServers":{"srv":{"url":"https://x","oauth":{"clientSecret":"literal"}}}}`), AddParseOptions{})
	requireAddCode(t, err, failure.CodeMCPSecret)
	_, err = ParseAdd(rawInput(t, `{"mcpServers":{"srv":{"command":"npx","oauth":{}}}}`), AddParseOptions{})
	requireAddCode(t, err, failure.CodeMCPField)
}

func TestMaskDefinitionNeverShowsSecrets(t *testing.T) {
	const secret = "invented-secret-9981"
	def := Definition{
		Name:    "srv",
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "run --key=" + secret,
		Args:    []string{"--token", "-" + secret, "--x=${VAR:-defaultsecret}", "Bearer literalvalue", "Server=x;Password=passvalue;", `{"api_key":"jsonsceret"}`},
		Env:     map[string]string{"A": "literal-env"},
		Headers: map[string]string{"X": "Bearer literal-header"},
		URL:     "https://user:pass@example.com/mcp?token=querysecret",
		OpenCode: map[string]json.RawMessage{
			"oauth": json.RawMessage(`{"clientId":"literal-id","scope":"read","authServerMetadataUrl":"https://auth.example.com/meta"}`),
		},
	}
	masked := MaskDefinition(def)
	data, err := Marshal(masked)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, needle := range []string{secret, "defaultsecret", "literalvalue", "passvalue", "jsonsceret", "literal-env", "literal-header", "querysecret", "literal-id", "pass@"} {
		if strings.Contains(text, needle) {
			t.Errorf("masked definition leaked %q:\n%s", needle, text)
		}
	}
	if !strings.Contains(text, "***") {
		t.Errorf("masked output has no ***:\n%s", text)
	}
	// Sensitive flag followed by a value starting with '-' is still masked.
	args := maskArgs([]string{"--token", "-not-a-flag", "--ok", "value"})
	if args[1] != "***" || args[3] != "value" {
		t.Errorf("masked args = %v", args)
	}
}

func TestReadTerminalPasteNeverLeavesLines(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{
			name:  "colon key before object",
			input: "\"mcpServers\":\n{\n  \"a\": {\"command\": \"npx\"}\n}\n",
		},
		{
			name:  "blank line before brace",
			input: "\"mcpServers\":\n\n{\n  \"a\": {\"command\": \"npx\"}\n}\n",
		},
		{
			name:  "prose with quote",
			input: "Add this to \"config.json\":\n{\"mcpServers\":{\"a\":{\"command\":\"npx\"}}}\n",
		},
		{
			name:  "prose with braces",
			input: "Use {your} values:\n{\"mcpServers\":{\"a\":{\"command\":\"npx\"}}}\n",
		},
		{
			name:  "shell command continuation",
			input: "claude mcp add gh -e T=\"abc\" \\\n  --transport http\n",
		},
		{
			name:  "inline fence in prose",
			input: "text before ```json\n{\"mcpServers\":{}}\n```\nafter\n",
		},
		{
			name:  "trailing line comment after comma",
			input: "\"a\": {\"command\": \"npx\"}, // x\n\"b\": {\"command\": \"y\"}\n",
		},
		{
			name:  "trailing block comment after comma",
			input: "\"a\": {\"command\": \"npx\"}, /* x */\n\"b\": {\"command\": \"y\"}\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader(tc.input)
			if _, err := ReadAllInput(r, true); err != nil {
				t.Fatal(err)
			}
			rest, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			if len(rest) != 0 {
				t.Errorf("unread input left for the terminal: %q", rest)
			}
		})
	}
}

func TestAddRejectsSecretsInFlagsAndCommandStrings(t *testing.T) {
	const secret = "invented-value-4821"
	cases := []struct {
		name  string
		input string
		field string
	}{
		{
			name:  "separate flag single dash value",
			input: `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","-` + secret + `"]}}}`,
			field: "args",
		},
		{
			name:  "sensitive flag inside args string",
			input: `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --api-key ` + secret + `"]}}}`,
			field: "args",
		},
		{
			name:  "sensitive flag equals inside args string",
			input: `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --api-key=` + secret + `"]}}}`,
			field: "args",
		},
		{
			name:  "env assignment inside args string",
			input: `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv API_KEY=` + secret + `"]}}}`,
			field: "args",
		},
		{
			name:  "sensitive flag quoted inside args string",
			input: `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --token=\"` + secret + `\""]}}}`,
			field: "args",
		},
		{
			name:  "sensitive flag inside command string",
			input: `{"mcpServers":{"srv":{"command":"srv --api-key ` + secret + `"}}}`,
			field: "command",
		},
		{
			name:  "password flag inside command string",
			input: `{"mcpServers":{"srv":{"command":"srv --password ` + secret + `"}}}`,
			field: "command",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAdd(rawInput(t, tc.input), AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			if ferr.Params["server"] != "srv" || ferr.Params["field"] != tc.field {
				t.Errorf("params = %+v, want server srv field %s", ferr.Params, tc.field)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) {
					t.Errorf("error leaked secret: %+v", ferr.Params)
				}
			}
		})
	}
}

func TestAddAcceptsNonSecretFlagAndAssignmentValues(t *testing.T) {
	cases := map[string]string{
		"next long flag":             `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","--verbose"]}}}`,
		"reference value":            `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","${KEY}"]}}}`,
		"only references":            `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","${A}${B}"]}}}`,
		"non-secret boolean":         `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","true"]}}}`,
		"non-secret none":            `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","none"]}}}`,
		"excluded flag name":         `{"mcpServers":{"srv":{"command":"npx","args":["--token-file","x"]}}}`,
		"excluded assignment name":   `{"mcpServers":{"srv":{"command":"npx","args":["TOKEN_FILE=x"]}}}`,
		"flag reference in string":   `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --api-key ${KEY}"]}}}`,
		"assign reference in string": `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv API_KEY=${KEY}"]}}}`,
		"next long flag in string":   `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --api-key --verbose"]}}}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseAdd(rawInput(t, input), AddParseOptions{}); err != nil {
				t.Errorf("non-secret rejected: %v", err)
			}
		})
	}
}

func TestAddConvertsLiteralFlagAndAssignmentValues(t *testing.T) {
	const literal = "invented-literal-4821"
	cases := []struct {
		name string
		args string
		want []string
		gone string
	}{
		{
			name: "separate sensitive flag",
			args: `["--api-key","` + literal + `"]`,
			want: []string{"--api-key", "${SRV_API_KEY}"},
			gone: literal,
		},
		{
			name: "equals sensitive flag",
			args: `["--token=` + literal + `"]`,
			want: []string{"--token=${SRV_TOKEN}"},
			gone: literal,
		},
		{
			name: "header flag bearer",
			args: `["-H","Authorization: Bearer ` + literal + `"]`,
			want: []string{"-H", "Authorization: Bearer ${SRV_AUTHORIZATION}"},
			gone: literal,
		},
		{
			name: "environment assignment",
			args: `["API_KEY=` + literal + `"]`,
			want: []string{"API_KEY=${SRV_API_KEY}"},
			gone: literal,
		},
		{
			name: "sensitive key path",
			args: `["--key","/path/k.pem"]`,
			want: []string{"--key", "${SRV_KEY}"},
			gone: "/path/k.pem",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","args":`+tc.args+`}}}`, AddParseOptions{})
			def := result.Servers[0].Def
			if len(def.Args) != len(tc.want) {
				t.Fatalf("args = %#v, want %#v", def.Args, tc.want)
			}
			for i := range tc.want {
				if def.Args[i] != tc.want[i] {
					t.Errorf("arg %d = %q, want %q", i, def.Args[i], tc.want[i])
				}
			}
			data, err := Marshal(def)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), tc.gone) {
				t.Errorf("marshaled definition kept literal %q: %s", tc.gone, data)
			}
		})
	}
}

func TestAddLeavesNonSecretFlagValuesUnchanged(t *testing.T) {
	cases := []struct {
		name string
		args string
		want []string
	}{
		{
			name: "non-sensitive header",
			args: `["--header","X-A: b"]`,
			want: []string{"--header", "X-A: b"},
		},
		{
			name: "file flag",
			args: `["--token-file","/p"]`,
			want: []string{"--token-file", "/p"},
		},
		{
			name: "auth none",
			args: `["--auth","none"]`,
			want: []string{"--auth", "none"},
		},
		{
			name: "api key reference",
			args: `["--api-key","${K}"]`,
			want: []string{"--api-key", "${K}"},
		},
		{
			name: "sensitive flag followed by flag",
			args: `["--api-key","--verbose"]`,
			want: []string{"--api-key", "--verbose"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","args":`+tc.args+`}}}`, AddParseOptions{})
			got := result.Servers[0].Def.Args
			if len(got) != len(tc.want) {
				t.Fatalf("args = %#v, want %#v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("arg %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestMaskDefinitionMasksQueryAndFragmentWithoutScheme(t *testing.T) {
	const secret = "invented-query-secret-7781"
	remote := Definition{
		Name:   "remote",
		Format: SupportedFormat,
		Type:   TypeRemote,
		URL:    "${BASE}/mcp?page=2&token=" + secret + "#part?key=" + secret,
	}
	remoteData, err := Marshal(MaskDefinition(remote))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remoteData), secret) {
		t.Errorf("masked remote URL leaked secret: %s", remoteData)
	}
	if !strings.Contains(string(remoteData), "***") {
		t.Errorf("masked remote URL has no ***: %s", remoteData)
	}
	local := Definition{
		Name:    "local",
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"--url=${B}/x?a=1&key=" + secret, "${B}/y?token=" + secret},
	}
	localData, err := Marshal(MaskDefinition(local))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(localData), secret) {
		t.Errorf("masked args leaked secret: %s", localData)
	}
	if !strings.Contains(string(localData), "***") {
		t.Errorf("masked args have no ***: %s", localData)
	}
}

func TestSafeAddParamMasksTokenShapedNames(t *testing.T) {
	token := "ghp_" + "inventedtoken123456"
	if got := safeAddParam(token); got != "?" {
		t.Errorf("safeAddParam(token) = %q, want ?", got)
	}
	if got := safeAddParam("plain-name"); got != "plain-name" {
		t.Errorf("safeAddParam(plain) = %q", got)
	}
	cases := map[string]string{
		"root key":    `{"mcpServers":{},"` + token + `":1}`,
		"field name":  `{"mcpServers":{"srv":{"command":"npx","` + token + `":"x"}}}`,
		"header key":  `{"mcpServers":{"srv":{"url":"https://x","headers":{"` + token + `":"x"}}}}`,
		"env key":     `{"mcpServers":{"srv":{"command":"npx","env":{"` + token + `":"x"}}}}`,
		"server name": `{"mcpServers":{"` + token + `":{"command":"npx"}}}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
			if err == nil {
				t.Fatal("expected an error")
			}
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal(err)
			}
			for key, value := range ferr.Params {
				if strings.Contains(key, token) || strings.Contains(value, token) {
					t.Errorf("error echoed token: %+v", ferr.Params)
				}
			}
		})
	}
}
