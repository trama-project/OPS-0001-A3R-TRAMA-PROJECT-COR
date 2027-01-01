package mcp

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestPln0034CorrectionMaskCoversQuotedAndHeaderSecrets(t *testing.T) {
	const secret = "inventedMask9981"
	cases := map[string]Definition{
		"command flag double quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `tool --api-key "` + secret + `"`,
		},
		"command flag single quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `tool --api-key='` + secret + `'`,
		},
		"command env double quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `API_KEY="` + secret + `" tool`,
		},
		"command env single quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `API_KEY='` + secret + `' tool`,
		},
		"args header single quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: "sh",
			Args:    []string{"-c", `curl -H 'X-Api-Key: ` + secret + `' x`},
		},
		"args header double quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: "sh",
			Args:    []string{"-c", `curl -H "Authorization: ` + secret + `" x`},
		},
		"args long header single quotes": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: "sh",
			Args:    []string{"-c", `curl --header 'X-Api-Key: ` + secret + `' x`},
		},
		"command short header": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `sh -H X-Api-Key: ` + secret,
		},
		"command short header equals": {
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: `sh -H=X-Api-Key: ` + secret,
		},
	}
	for name, def := range cases {
		t.Run(name, func(t *testing.T) {
			data, err := Marshal(def)
			if err != nil {
				t.Fatal(err)
			}
			if !HasLiteralSecret(data) {
				t.Fatalf("HasLiteralSecret(%s) = false, want true", data)
			}
			masked := MaskDefinition(def)
			maskedData, err := Marshal(masked)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(maskedData), secret) {
				t.Errorf("masked definition leaked secret: %s", maskedData)
			}
			if HasLiteralSecret(maskedData) {
				t.Errorf("masked definition still flagged: %s", maskedData)
			}
		})
	}
}

func TestPln0034CorrectionMaskKeepsPreciseOutput(t *testing.T) {
	def := Definition{
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "tool --api-key invented-precise-11",
		Args:    []string{"--api-key", "invented-precise-22"},
	}
	masked := MaskDefinition(def)
	if masked.Command != "tool --api-key ***" {
		t.Errorf("masked command = %q, want precise mask", masked.Command)
	}
	if len(masked.Args) != 2 || masked.Args[0] != "--api-key" || masked.Args[1] != "***" {
		t.Errorf("masked args = %v, want precise mask", masked.Args)
	}
}

func TestPln0034CorrectionGLPatPlaceholder(t *testing.T) {
	result := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","glpat-your-token"]}}}`, AddParseOptions{})
	def := result.Servers[0].Def
	if len(def.Args) != 2 || def.Args[1] != "${SRV_API_KEY}" {
		t.Fatalf("args = %v, want substituted glpat placeholder", def.Args)
	}
	if strings.Contains(def.Args[0]+def.Args[1], "glpat-") {
		t.Errorf("definition kept glpat marker: %v", def.Args)
	}

	real := "glpat-" + "A1b2C3d4e5f6G7h8I9j0"
	input := `{"mcpServers":{"srv":{"command":"npx","args":["--api-key",` + jsonString(real) + `]}}}`
	_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
	ferr := requireAddCode(t, err, failure.CodeMCPSecret)
	for _, value := range ferr.Params {
		if strings.Contains(value, real) {
			t.Errorf("error leaked token: %+v", ferr.Params)
		}
	}
}

func TestPln0034CorrectionUndeclaredURLVariable(t *testing.T) {
	input := `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://h.example/{UNDECLARED}/mcp"}]}`
	_, err := parseServerJSONInput(t, input, AddParseOptions{})
	ferr := requireServerJSONError(t, err, failure.CodeMCPField, "error.mcp.serverjson.url_variable")
	if ferr.Params["field"] != "url" {
		t.Errorf("field = %q, want url", ferr.Params["field"])
	}
}

func placeholderRefs(def Definition) map[string]bool {
	refs := map[string]bool{}
	for _, name := range def.References() {
		refs[name] = true
	}
	if names, err := scanRefNames(def.Command, true); err == nil {
		for _, name := range names {
			refs[name] = true
		}
	}
	return refs
}

func TestPln0034CorrectionPlaceholderWarningsReferenced(t *testing.T) {
	cases := map[string]string{
		"json header mixed": `{"mcpServers":{"srv":{"command":"x","args":["--header","X-Api-Key: sk-your-key S"]}}}`,
		"serverjson url":    `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://h.example/sk-your-key?tenant={tenant}","variables":{"tenant":{"isRequired":true}}}]}`,
		"serverjson header": `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://h.example/mcp","headers":[{"name":"X-Api-Key","value":"sk-your-key S"}]}]}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			var result AddResult
			var err error
			if strings.HasPrefix(input, `{"mcpServers"`) {
				result = parseAdd(t, input, AddParseOptions{})
			} else {
				result, err = parseServerJSONInput(t, input, AddParseOptions{})
				if err != nil {
					t.Fatal(err)
				}
			}
			server := result.Servers[0]
			refs := placeholderRefs(server.Def)
			for _, variable := range server.PlaceholderVars {
				if !refs[variable] {
					t.Errorf("W_MCP_PLACEHOLDER names %q but final definition references %v (def=%+v)", variable, refs, server.Def)
				}
			}
		})
	}
}

func TestPln0034CorrectionQuotedReferencesNotSecrets(t *testing.T) {
	good := []string{
		`API_KEY="${API_KEY}" tool`,
		`API_KEY='${API_KEY}' tool`,
	}
	for _, arg := range good {
		t.Run("accepted/"+arg, func(t *testing.T) {
			def := Definition{Format: SupportedFormat, Type: TypeLocal, Command: "sh", Args: []string{"-c", arg}}
			data, err := Marshal(def)
			if err != nil {
				t.Fatal(err)
			}
			if HasLiteralSecret(data) {
				t.Errorf("HasLiteralSecret(%s) = true, want false", data)
			}
			result := parseAdd(t, `{"mcpServers":{"srv":{"command":"sh","args":["-c",`+jsonString(arg)+`]}}}`, AddParseOptions{})
			if got := result.Servers[0].Def.Args; len(got) != 2 || got[1] != arg {
				t.Errorf("args = %v, want preserved %q", got, arg)
			}
		})
	}
	const secret = "inventedQuoted6672"
	bad := []string{
		`API_KEY="` + secret + `" tool`,
		`API_KEY='` + secret + `' tool`,
		`API_KEY="${API_KEY} ` + secret + `" tool`,
		`API_KEY='${API_KEY} ` + secret + `' tool`,
		`API_KEY="${API_KEY}` + secret + `" tool`,
		`API_KEY='${API_KEY}` + secret + `' tool`,
	}
	for _, arg := range bad {
		t.Run("rejected/"+arg, func(t *testing.T) {
			def := Definition{Format: SupportedFormat, Type: TypeLocal, Command: "sh", Args: []string{"-c", arg}}
			data, err := Marshal(def)
			if err != nil {
				t.Fatal(err)
			}
			if !HasLiteralSecret(data) {
				t.Errorf("HasLiteralSecret(%s) = false, want true", data)
			}
			input := `{"mcpServers":{"srv":{"command":"sh","args":["-c",` + jsonString(arg) + `]}}}`
			_, err = ParseAdd(rawInput(t, input), AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, arg) {
					t.Errorf("error leaked argument: %+v", ferr.Params)
				}
			}
		})
	}
}
