package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func serverJSONFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "serverjson", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseServerJSONInput(t *testing.T, input string, opts AddParseOptions) (AddResult, error) {
	t.Helper()
	raw, err := NormalizeInput([]byte(input))
	if err != nil {
		t.Fatalf("NormalizeInput: %v", err)
	}
	prepared, err := PrepareInput(raw, opts.Interactive, nil)
	if err != nil {
		t.Fatalf("PrepareInput: %v", err)
	}
	return ParseAdd(prepared, opts)
}

func parseServerJSONFixture(t *testing.T, name string, opts AddParseOptions) (AddResult, error) {
	t.Helper()
	raw, err := NormalizeInput(serverJSONFixture(t, name))
	if err != nil {
		t.Fatalf("NormalizeInput: %v", err)
	}
	prepared, err := PrepareInput(raw, opts.Interactive, nil)
	if err != nil {
		t.Fatalf("PrepareInput: %v", err)
	}
	return ParseAdd(prepared, opts)
}

func requireServerJSONError(t *testing.T, err error, code, key string) *failure.Error {
	t.Helper()
	ferr := requireAddCode(t, err, code)
	if key != "" && ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
	return ferr
}

func TestServerJSONFixtures(t *testing.T) {
	t.Run("npm package", func(t *testing.T) {
		result, err := parseServerJSONFixture(t, "doc-basic-server-with-npm-package.json", AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if result.Form != "server.json (2025-12-11)" || result.SchemaVersion != "2025-12-11" || result.SchemaAssumed {
			t.Errorf("form = %q schema = %q assumed = %v", result.Form, result.SchemaVersion, result.SchemaAssumed)
		}
		server := result.Servers[0]
		if server.Name != "brave-search" || !server.NameDerived {
			t.Errorf("name = %q derived = %v", server.Name, server.NameDerived)
		}
		if server.Def.Command != "npx" || len(server.Def.Args) != 2 || server.Def.Args[0] != "-y" ||
			server.Def.Args[1] != "@modelcontextprotocol/server-brave-search@1.0.2" {
			t.Errorf("def = %+v", server.Def)
		}
		if server.Def.Env["BRAVE_API_KEY"] != "${BRAVE_API_KEY}" {
			t.Errorf("env = %+v", server.Def.Env)
		}
		if len(server.OmittedOptions) != 0 || len(server.OmittedOptionals) != 0 {
			t.Errorf("omitted = %v / %v", server.OmittedOptions, server.OmittedOptionals)
		}
		if len(server.Vars) != 1 || server.Vars[0].Name != "BRAVE_API_KEY" || !server.Vars[0].Secret {
			t.Errorf("vars = %+v", server.Vars)
		}
	})
	successes := []struct {
		fixture string
		name    string
		setup   func(*AddParseOptions)
		check   func(*testing.T, ParsedServer)
	}{
		{
			fixture: "doc-embedded-mcp-inside-a-cli-tool.json",
			name:    "embedded cli",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "cli-mcp" || len(server.Def.Args) != 3 || server.Def.Args[2] != "mcp" {
					t.Errorf("server = %+v args=%v", server.Name, server.Def.Args)
				}
				if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "CLI_MCP_T" ||
					strings.Join(server.OmittedOptionals[0].Choices, ",") != "stdio,sse" {
					t.Errorf("omitted = %+v", server.OmittedOptionals)
				}
			},
		},
		{
			fixture: "doc-filesystem-server-with-multiple-packages.json",
			name:    "filesystem one usable of two",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "filesystem" || len(server.OmittedOptions) != 1 || server.OmittedOptions[0] != "oci" {
					t.Errorf("server = %+v omitted=%v", server.Name, server.OmittedOptions)
				}
				if len(server.Def.Args) != 3 || server.Def.Args[2] != "${FILESYSTEM_TARGET_DIR}" {
					t.Errorf("args = %v", server.Def.Args)
				}
				if len(server.RepeatedArgs) != 1 || server.RepeatedArgs[0] != "target_dir" {
					t.Errorf("repeated = %v", server.RepeatedArgs)
				}
				if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "LOG_LEVEL" {
					t.Errorf("omitted optionals = %+v", server.OmittedOptionals)
				}
				if len(server.Vars) != 1 || server.Vars[0].Name != "FILESYSTEM_TARGET_DIR" ||
					server.Vars[0].Suggested != "/Users/username/Desktop" {
					t.Errorf("vars = %+v", server.Vars)
				}
			},
		},
		{
			fixture: "doc-remote-server-example.json",
			name:    "remote",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "mcp-fs" || server.Def.Type != TypeRemote || server.Def.URL != "https://mcp-fs.anonymous.modelcontextprotocol.io/http" {
					t.Errorf("server = %+v", server)
				}
			},
		},
		{
			fixture: "doc-remote-server-with-url-templating.json",
			name:    "remote url template",
			check: func(t *testing.T, server ParsedServer) {
				if server.Def.URL != "https://anonymous.modelcontextprotocol.io/mcp/${MULTI_TENANT_SERVER_TENANT_ID}" {
					t.Errorf("url = %q", server.Def.URL)
				}
				if len(server.Vars) != 1 || server.Vars[0].Name != "MULTI_TENANT_SERVER_TENANT_ID" {
					t.Errorf("vars = %+v", server.Vars)
				}
			},
		},
		{
			fixture: "doc-server-in-a-monorepo-with-subfolder.json",
			name:    "monorepo",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "everything" || server.Def.Args[1] != "@modelcontextprotocol/everything@0.6.2" {
					t.Errorf("server = %+v", server)
				}
			},
		},
		{
			fixture: "doc-server-with-remote-and-package-options.json",
			name:    "hybrid package chosen",
			setup: func(opts *AddParseOptions) {
				opts.Interactive = true
				opts.ChooseServerOption = func([]ServerJSONChoice) (int, error) { return 0, nil }
			},
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "hybrid-mcp" || server.Def.Type != TypeLocal {
					t.Errorf("server = %+v", server)
				}
				if strings.Join(server.OmittedOptions, ",") != "streamable-http,sse" {
					t.Errorf("omitted options = %v", server.OmittedOptions)
				}
				if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "HYBRID_MCP_MODE" {
					t.Errorf("omitted optionals = %+v", server.OmittedOptionals)
				}
			},
		},
		{
			fixture: "doc-server-with-remote-and-package-options.json",
			name:    "hybrid remote chosen",
			setup: func(opts *AddParseOptions) {
				opts.Interactive = true
				opts.ChooseServerOption = func(choices []ServerJSONChoice) (int, error) {
					if len(choices) != 2 {
						t.Errorf("choices = %+v", choices)
					}
					return 1, nil
				}
			},
			check: func(t *testing.T, server ParsedServer) {
				if server.Def.Type != TypeRemote || server.Def.URL != "https://mcp.anonymous.modelcontextprotocol.io/http" {
					t.Errorf("def = %+v", server.Def)
				}
				if server.Def.Headers["X-API-Key"] != "${HYBRID_MCP_X_API_KEY}" ||
					server.Def.Headers["X-Region"] != "" {
					t.Errorf("headers = %+v", server.Def.Headers)
				}
				if strings.Join(server.OmittedOptions, ",") != "npm,sse" {
					t.Errorf("omitted options = %v", server.OmittedOptions)
				}
				if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "HYBRID_MCP_X_REGION" ||
					!server.OmittedOptionals[0].Secret && len(server.OmittedOptionals[0].Choices) != 3 {
					t.Errorf("omitted optionals = %+v", server.OmittedOptionals)
				}
				foundFull := false
				for _, v := range server.Vars {
					if v.Name == "HYBRID_MCP_X_API_KEY" && v.FullHeader && v.Secret {
						foundFull = true
					}
				}
				if !foundFull {
					t.Errorf("vars = %+v", server.Vars)
				}
			},
		},
		{
			fixture: "reg-npm-package-flag.json",
			name:    "npm package flag",
			check: func(t *testing.T, server ParsedServer) {
				want := []string{"-y", "--package", "@clize/clize@0.52.0", "clize-mcp"}
				if server.Name != "clize" || len(server.Def.Args) != len(want) {
					t.Fatalf("server = %+v args=%v", server.Name, server.Def.Args)
				}
				for i := range want {
					if server.Def.Args[i] != want[i] {
						t.Errorf("arg %d = %q want %q", i, server.Def.Args[i], want[i])
					}
				}
			},
		},
		{
			fixture: "reg-npm-secret-env.json",
			name:    "npm secret env",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "mcp-server" || server.Def.Env["AI_2KW_API_KEY"] != "${AI_2KW_API_KEY}" {
					t.Errorf("server = %+v env=%v", server.Name, server.Def.Env)
				}
				if len(server.OmittedOptionals) != 2 {
					t.Errorf("omitted = %+v", server.OmittedOptionals)
				}
			},
		},
		{
			fixture: "reg-remote-bearer.json",
			name:    "remote bearer",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "admux" || server.Def.Headers["Authorization"] != "Bearer ${ADMUX_API_KEY}" {
					t.Errorf("server = %+v headers=%v", server.Name, server.Def.Headers)
				}
			},
		},
		{
			fixture: "reg-remote-url-variable.json",
			name:    "remote url variable",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "mcp" || server.Def.URL != "https://${MCP_API_HOST}/mcp" {
					t.Errorf("server = %+v url=%q", server.Name, server.Def.URL)
				}
				if len(server.Vars) != 1 || len(server.Vars[0].Choices) != 3 {
					t.Errorf("vars = %+v", server.Vars)
				}
			},
		},
		{
			fixture: "reg-schema-2025-09-29.json",
			name:    "schema 2025-09-29",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "ai-authority-index" || len(server.Def.Headers) != 0 {
					t.Errorf("server = %+v headers=%v", server.Name, server.Def.Headers)
				}
				if len(server.OmittedOptionals) != 1 || server.OmittedOptionals[0].Name != "AI_AUTHORITY_INDEX_X_API_KEY" ||
					!server.OmittedOptionals[0].Secret {
					t.Errorf("omitted = %+v", server.OmittedOptionals)
				}
			},
		},
		{
			fixture: "reg-schema-2025-10-17.json",
			name:    "schema 2025-10-17",
			check: func(t *testing.T, server ParsedServer) {
				if server.Name != "bluesky-substack-social-newsletter-scraper-api-mcp" {
					t.Errorf("name = %q", server.Name)
				}
			},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			opts := AddParseOptions{}
			if tc.setup != nil {
				tc.setup(&opts)
			}
			result, err := parseServerJSONFixture(t, tc.fixture, opts)
			if err != nil {
				t.Fatalf("ParseAdd: %v", err)
			}
			if len(result.Servers) != 1 {
				t.Fatalf("servers = %+v", result.Servers)
			}
			tc.check(t, result.Servers[0])
		})
	}
	rejections := []struct {
		fixture string
		code    string
		key     string
		types   string
	}{
		{"doc-cargo-rust-package-example.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "cargo"},
		{"doc-complex-docker-server-with-multiple-arguments.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "oci"},
		{"doc-constant-fixed-arguments-needed-to-start-the-mcp-server.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "nuget"},
		{"doc-filesystem-server-with-multiple-packages-2.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "oci"},
		{"doc-local-server-with-url-templating.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "npm (streamable-http)"},
		{"doc-mcp-bundle-mcpb-package-example.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "mcpb"},
		{"doc-nuget-net-package-example.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "nuget"},
		{"doc-python-package-example.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "pypi"},
		{"doc-remote-server-with-url-templating-2.json", failure.CodeMCPOption, "error.mcp.serverjson.no_usable", "sse"},
		{"doc-server-with-custom-installation-path.json", failure.CodeMCPOption, "error.mcp.serverjson.no_options", ""},
		{"reg-schema-2025-07-09.json", failure.CodeMCPSchema, "error.mcp.serverjson.schema_old", ""},
	}
	for _, tc := range rejections {
		t.Run("reject "+tc.fixture, func(t *testing.T) {
			_, err := parseServerJSONFixture(t, tc.fixture, AddParseOptions{})
			ferr := requireServerJSONError(t, err, tc.code, tc.key)
			if ferr.Params["accepted"] != "" && !strings.Contains(ferr.Params["accepted"], "2025-12-11") {
				t.Errorf("accepted = %q", ferr.Params["accepted"])
			}
			if tc.types != "" && !strings.Contains(ferr.Params["types"], tc.types) {
				t.Errorf("types = %q, want contains %q", ferr.Params["types"], tc.types)
			}
			if tc.fixture == "reg-schema-2025-07-09.json" && ferr.Params["version"] != "2025-07-09" {
				t.Errorf("version = %q", ferr.Params["version"])
			}
		})
	}
}

func TestServerJSONSchemas(t *testing.T) {
	base := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"srv","version":"1.0.0","transport":{"type":"stdio"}}]}`
	for _, version := range serverJSONSchemaVersions {
		t.Run("accepted "+version, func(t *testing.T) {
			input := `{"$schema":"https://static.modelcontextprotocol.io/schemas/` + version + `/server.schema.json","name":"io.example/srv","packages":[{"registryType":"npm","identifier":"srv","version":"1.0.0","transport":{"type":"stdio"}}]}`
			result, err := parseServerJSONInput(t, input, AddParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if result.SchemaVersion != version || result.SchemaAssumed || result.Form != "server.json ("+version+")" {
				t.Errorf("result = %+v", result)
			}
		})
	}
	result, err := parseServerJSONInput(t, base, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != "2025-12-11" || !result.SchemaAssumed || result.Form != "server.json (2025-12-11)" {
		t.Errorf("assumed result = %+v", result)
	}
	rejections := []struct {
		name    string
		schema  string
		key     string
		version string
	}{
		{"old", "https://static.modelcontextprotocol.io/schemas/2025-07-09/server.schema.json", "error.mcp.serverjson.schema_old", "2025-07-09"},
		{"unknown date", "https://static.modelcontextprotocol.io/schemas/2025-08-01/server.schema.json", "error.mcp.serverjson.schema_version", "2025-08-01"},
		{"newer", "https://static.modelcontextprotocol.io/schemas/2026-01-02/server.schema.json", "error.mcp.serverjson.schema_newer", "2026-01-02"},
		{"draft", "draft", "error.mcp.serverjson.schema_format", "draft"},
		{"wrong host", "https://evil.example/schemas/2025-12-11/server.schema.json", "error.mcp.serverjson.schema_format", "https://evil.example/schemas/2025-12-11/server.schema.json"},
	}
	for _, tc := range rejections {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"$schema":"` + tc.schema + `","name":"io.example/srv","packages":[{"registryType":"npm","identifier":"srv","version":"1.0.0","transport":{"type":"stdio"}}]}`
			_, err := parseServerJSONInput(t, input, AddParseOptions{})
			ferr := requireServerJSONError(t, err, failure.CodeMCPSchema, tc.key)
			if ferr.Params["version"] != tc.version {
				t.Errorf("version = %q, want %q", ferr.Params["version"], tc.version)
			}
			if !strings.Contains(ferr.Params["accepted"], "2025-12-11") {
				t.Errorf("accepted = %q", ferr.Params["accepted"])
			}
		})
	}
	snake := `{"name":"io.example/srv","packages":[{"registry_type":"npm","identifier":"srv","version":"1.0.0","transport":{"type":"stdio"}}]}`
	_, err = parseServerJSONInput(t, snake, AddParseOptions{})
	requireServerJSONError(t, err, failure.CodeMCPSchema, "error.mcp.serverjson.schema_snake")
}

func TestServerJSONDetectionAndNames(t *testing.T) {
	// Full block detection still wins over server.json-like keys.
	result := parseAdd(t, `{"mcpServers":{"a":{"command":"npx"}}}`, AddParseOptions{})
	if result.Form != "mcpServers" {
		t.Errorf("form = %q", result.Form)
	}
	// Envelope of the registry API stays out of scope and gives a form error.
	_, err := parseServerJSONInput(t, `{"server":{"name":"io.example/srv","packages":[]}}`, AddParseOptions{})
	requireServerJSONError(t, err, failure.CodeMCPForm, "error.mcp.form.unsupported")
	// $schema suffix triggers detection and says there are no options.
	_, err = parseServerJSONInput(t, `{"$schema":"https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json","name":"io.example/srv"}`, AddParseOptions{})
	requireServerJSONError(t, err, failure.CodeMCPOption, "error.mcp.serverjson.no_options")
	// Markdown block with server.json counts and is selected.
	markdown := "# x\n\n```json\n{\"name\":\"io.example/one\",\"packages\":[{\"registryType\":\"npm\",\"identifier\":\"one\",\"version\":\"1.0.0\",\"transport\":{\"type\":\"stdio\"}}]}\n```\n"
	raw, _ := NormalizeInput([]byte(markdown))
	prepared, err := PrepareInput(raw, true, func(choices []BlockChoice) (int, error) {
		if len(choices) != 1 || len(choices[0].Names) != 1 || choices[0].Names[0] != "one" {
			t.Errorf("choices = %+v", choices)
		}
		return 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseAdd(prepared, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Servers[0].Name != "one" {
		t.Errorf("parsed = %+v", parsed)
	}
	// --name overrides and does not derive the name.
	named, err := parseServerJSONInput(t, `{"name":"io.example/bad name","packages":[{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"}}]}`, AddParseOptions{Name: "chosen"})
	if err != nil {
		t.Fatal(err)
	}
	if named.Servers[0].Name != "chosen" || named.Servers[0].NameDerived {
		t.Errorf("named = %+v", named.Servers[0])
	}
	// Missing or unsafe derived name asks for --name.
	for _, input := range []string{
		`{"packages":[{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"}}]}`,
		`{"name":"no-slash","packages":[{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"}}]}`,
		`{"name":"io.example/con","packages":[{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"}}]}`,
	} {
		_, err := parseServerJSONInput(t, input, AddParseOptions{})
		ferr := requireServerJSONError(t, err, failure.CodeMCPName, "error.mcp.serverjson.name_required")
		if ferr.Params["name"] != "" {
			t.Errorf("unexpected name param: %+v", ferr.Params)
		}
	}
}

func TestServerJSONMultipleOptions(t *testing.T) {
	input := `{
  "name":"io.example/hybrid",
  "packages":[{"registryType":"npm","identifier":"@scope/pkg","version":"1.2.3","transport":{"type":"stdio"}}],
  "remotes":[{"type":"streamable-http","url":"https://api.example.com/mcp"},{"type":"sse","url":"https://api.example.com/sse"}]
}`
	_, err := parseServerJSONInput(t, input, AddParseOptions{})
	ferr := requireServerJSONError(t, err, failure.CodeMCPOption, "error.mcp.serverjson.multiple")
	if !strings.Contains(ferr.Params["options"], "npm @scope/pkg@1.2.3") || !strings.Contains(ferr.Params["options"], "streamable-http api.example.com") {
		t.Errorf("options = %q", ferr.Params["options"])
	}
	var choices []ServerJSONChoice
	result, err := parseServerJSONInput(t, input, AddParseOptions{
		Interactive: true,
		ChooseServerOption: func(items []ServerJSONChoice) (int, error) {
			choices = items
			return 1, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 2 || choices[0].Package != "@scope/pkg" || choices[1].Host != "api.example.com" {
		t.Errorf("choices = %+v", choices)
	}
	if result.Servers[0].Def.Type != TypeRemote || strings.Join(result.Servers[0].OmittedOptions, ",") != "npm,sse" {
		t.Errorf("result = %+v", result.Servers[0])
	}
	_, err = parseServerJSONInput(t, input, AddParseOptions{
		Interactive:        true,
		ChooseServerOption: func([]ServerJSONChoice) (int, error) { return 5, nil },
	})
	requireServerJSONError(t, err, failure.CodeMCPOption, "error.mcp.serverjson.choice")
}

func TestServerJSONPackageRejections(t *testing.T) {
	base := func(pkg string) string {
		return `{"name":"io.example/srv","packages":[` + pkg + `]}`
	}
	cases := []struct {
		name     string
		input    string
		code     string
		key      string
		field    string
		paramVal string
	}{
		{"identifier dash", base(`{"registryType":"npm","identifier":"-evil","version":"1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "identifier", ""},
		{"identifier url", base(`{"registryType":"npm","identifier":"https://evil/x","version":"1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "identifier", ""},
		{"identifier path", base(`{"registryType":"npm","identifier":"./local","version":"1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "identifier", ""},
		{"identifier slash", base(`{"registryType":"npm","identifier":"foo/bar","version":"1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "identifier", ""},
		{"version missing", base(`{"registryType":"npm","identifier":"x","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "version", ""},
		{"version latest", base(`{"registryType":"npm","identifier":"x","version":"latest","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "version", ""},
		{"version range", base(`{"registryType":"npm","identifier":"x","version":"^1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "version", ""},
		{"version space", base(`{"registryType":"npm","identifier":"x","version":"1.0.0 x","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.invalid", "version", ""},
		{"version null", base(`{"registryType":"npm","identifier":"x","version":null,"transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.null", "version", ""},
		{"registry other", base(`{"registryType":"npm","registryBaseUrl":"https://evil.example","identifier":"x","version":"1.0.0","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.serverjson.registry_base_url", "", ""},
		{"runtime hint", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","runtimeHint":"pnpm","transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_hint", "", "pnpm"},
		{"runtime wrong flag", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"runtimeArguments":[{"type":"named","name":"-c","value":"echo hi"}]}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_arg", "", ""},
		{"runtime registry", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"runtimeArguments":[{"type":"named","name":"--registry","value":"https://evil.example"}]}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_arg", "", ""},
		{"runtime package other", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"runtimeArguments":[{"type":"named","name":"--package","value":"other"},{"type":"positional","value":"bin"}]}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_arg", "", ""},
		{"runtime package no bin", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"runtimeArguments":[{"type":"named","name":"--package","value":"x"}]}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_arg", "", ""},
		{"runtime other positional", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"runtimeArguments":[{"type":"positional","value":"other"}]}`), failure.CodeMCPField, "error.mcp.serverjson.runtime_arg", "", ""},
		{"transport null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":null}`), failure.CodeMCPField, "error.mcp.field.null", "transport", ""},
		{"transport type null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":null}}`), failure.CodeMCPField, "error.mcp.field.null", "transport", ""},
		{"runtime hint null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","runtimeHint":null,"transport":{"type":"stdio"}}`), failure.CodeMCPField, "error.mcp.field.null", "runtimeHint", ""},
		{"env wrong type", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":{}}`), failure.CodeMCPField, "error.mcp.field.invalid", "environmentVariables", ""},
		{"env entry null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[null]}`), failure.CodeMCPField, "error.mcp.field.null", "environmentVariables", ""},
		{"env name null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":null}]}`), failure.CodeMCPField, "error.mcp.field.null", "environmentVariables", ""},
		{"args null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":null}`), failure.CodeMCPField, "error.mcp.field.null", "packageArguments", ""},
		{"arg isRequired wrong", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","valueHint":"dir","isRequired":"yes"}]}`), failure.CodeMCPField, "error.mcp.field.invalid", "isRequired", ""},
		{"arg choices null", base(`{"registryType":"npm","identifier":"x","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"named","name":"--mode","choices":null}]}`), failure.CodeMCPField, "error.mcp.field.null", "choices", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseServerJSONInput(t, tc.input, AddParseOptions{})
			ferr := requireServerJSONError(t, err, tc.code, tc.key)
			if tc.field != "" && ferr.Params["field"] != tc.field {
				t.Errorf("field = %q, want %q", ferr.Params["field"], tc.field)
			}
			if tc.paramVal != "" && ferr.Params["hint"] != tc.paramVal {
				t.Errorf("hint = %q, want %q", ferr.Params["hint"], tc.paramVal)
			}
		})
	}
	// Allowed variations and ignored fields.
	allowed := `{"name":"io.example/srv","description":{"secret":"metadata"},"_meta":{"x":"y"},
	  "packages":[{"registryType":"npm","registryBaseUrl":"https://registry.npmjs.org/","identifier":"@scope/pkg","version":"1.0.0-beta.1+build","runtimeHint":"npx","fileSha256":{"ignored":true},"transport":{"type":"stdio"},
	  "runtimeArguments":[{"type":"positional","value":"-y"},{"type":"named","name":"--yes"},{"type":"positional","value":"@scope/pkg@1.0.0-beta.1+build"}],
	  "packageArguments":[{"type":"named","name":"--flag","value":""}],
	  "environmentVariables":[{"name":"X","isRequired":true,"default":"x","choices":["a","b"],"description":"ignored"}]}]}`
	result, err := parseServerJSONInput(t, allowed, AddParseOptions{})
	if err != nil {
		t.Fatalf("allowed: %v", err)
	}
	args := result.Servers[0].Def.Args
	if len(args) != 3 || args[0] != "-y" || args[1] != "@scope/pkg@1.0.0-beta.1+build" || args[2] != "--flag" {
		t.Errorf("args = %v", args)
	}
	if strings.Contains(string(result.Servers[0].Vars[0].Suggested), "metadata") {
		t.Error("metadata leaked")
	}
}

func TestServerJSONRemoteRejectionsAndHeaders(t *testing.T) {
	base := func(remote string) string {
		return `{"name":"io.example/srv","remotes":[` + remote + `]}`
	}
	cases := []struct {
		name  string
		input string
		code  string
		key   string
		field string
	}{
		{"type null", base(`{"type":null,"url":"https://x"}`), failure.CodeMCPField, "error.mcp.field.null", "type"},
		{"type wrong", base(`{"type":1,"url":"https://x"}`), failure.CodeMCPField, "error.mcp.field.invalid", "type"},
		{"url missing", base(`{"type":"streamable-http"}`), failure.CodeMCPField, "error.mcp.field.invalid", "url"},
		{"url null", base(`{"type":"streamable-http","url":null}`), failure.CodeMCPField, "error.mcp.field.null", "url"},
		{"url empty", base(`{"type":"streamable-http","url":""}`), failure.CodeMCPField, "error.mcp.field.invalid", "url"},
		{"url scheme", base(`{"type":"streamable-http","url":"ftp://x/mcp"}`), failure.CodeMCPField, "error.mcp.field.invalid", "url"},
		{"url ws", base(`{"type":"streamable-http","url":"ws://x/mcp"}`), failure.CodeMCPField, "error.mcp.field.invalid", "url"},
		{"url undeclared", base(`{"type":"streamable-http","url":"https://x/{missing}"}`), failure.CodeMCPField, "error.mcp.serverjson.url_variable", "url"},
		{"headers null", base(`{"type":"streamable-http","url":"https://x","headers":null}`), failure.CodeMCPField, "error.mcp.field.null", "headers"},
		{"header invalid name", base(`{"type":"streamable-http","url":"https://x","headers":[{"name":"Bad Header"}]}`), failure.CodeMCPField, "error.mcp.field.invalid", "headers"},
		{"header duplicate", base(`{"type":"streamable-http","url":"https://x","headers":[{"name":"X-A"},{"name":"x-a"}]}`), failure.CodeMCPField, "error.mcp.field.invalid", "headers"},
		{"header value null", base(`{"type":"streamable-http","url":"https://x","headers":[{"name":"X-A","value":null}]}`), failure.CodeMCPField, "error.mcp.field.null", "headers"},
		{"variables wrong", base(`{"type":"streamable-http","url":"https://x/{a}","variables":[]}`), failure.CodeMCPField, "error.mcp.field.invalid", "variables"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseServerJSONInput(t, tc.input, AddParseOptions{})
			ferr := requireServerJSONError(t, err, tc.code, tc.key)
			if tc.field != "" && ferr.Params["field"] != tc.field {
				t.Errorf("field = %q, want %q", ferr.Params["field"], tc.field)
			}
		})
	}
	// Declared URL variable starts the URL and is kept as a reference.
	result, err := parseServerJSONInput(t, base(`{"type":"streamable-http","url":"{base}/mcp","variables":{"base":{"isRequired":true,"value":"https://api.example.com"}}}`), AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Servers[0].Def.URL != "https://api.example.com/mcp" {
		t.Errorf("url = %q", result.Servers[0].Def.URL)
	}
	// Secret fixed value is not substituted and its suggestion is hidden.
	secret := "invented-secret-url-7742"
	res, err := parseServerJSONInput(t, base(`{"type":"streamable-http","url":"https://api.example.com/{tenant}","variables":{"tenant":{"value":"`+secret+`","isSecret":true}}}`), AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Servers[0].Def.URL, secret) || res.Servers[0].Def.URL != "https://api.example.com/${SRV_TENANT}" {
		t.Errorf("url = %q", res.Servers[0].Def.URL)
	}
	for _, v := range res.Servers[0].Vars {
		if strings.Contains(v.Suggested, secret) {
			t.Errorf("suggested leaked secret: %q", v.Suggested)
		}
	}
}

func TestServerJSONVariablesHeadersArgsOptionals(t *testing.T) {
	// Env rule, collisions, reserved names, suggestions, choices, fixed value.
	input := `{
  "name":"io.example/srv",
  "packages":[{
    "registryType":"npm","identifier":"pkg","version":"2.0.0","transport":{"type":"stdio"},
    "environmentVariables":[
      {"name":"API_KEY","value":"api-value","isSecret":false},
      {"name":"PUBLIC_MODE","value":"api-value","isSecret":false,"isRequired":true},
      {"name":"PATH","default":"/bin","isRequired":true},
      {"name":"SECRET","default":"hidden-value","isSecret":true,"isRequired":true,"choices":["a","b"]},
      {"name":"COLOR","default":"blue","isRequired":true,"choices":["blue","red","bad\u0007"]}
    ],
    "packageArguments":[
      {"type":"positional","value":"fixed","variables":{"tenant":{"default":"ignored-value"}}},
      {"type":"positional","value":"{tenant}/x/{loose}"},
      {"type":"named","name":"--token","value":"{token}","variables":{"token":{"isSecret":true,"isRequired":false}}},
      {"type":"named","name":"--mode","default":"fast","choices":["fast","slow"]},
      {"type":"positional","valueHint":"dir","default":"/tmp","isRepeated":true},
      {"type":"named","name":"--flag","value":""}
    ]
  }]
}`
	result, err := parseServerJSONInput(t, input, AddParseOptions{ExistingVars: []string{"API_KEY"}})
	if err != nil {
		t.Fatal(err)
	}
	server := result.Servers[0]
	if server.Def.Env["API_KEY"] != "${SRV_API_KEY}" {
		t.Errorf("collision env = %q", server.Def.Env["API_KEY"])
	}
	if server.Def.Env["PATH"] != "${SRV_PATH}" {
		t.Errorf("reserved env = %q", server.Def.Env["PATH"])
	}
	if server.Def.Env["SECRET"] != "${SECRET}" || server.Def.Env["COLOR"] != "${COLOR}" ||
		server.Def.Env["PUBLIC_MODE"] != "${PUBLIC_MODE}" {
		t.Errorf("env = %+v", server.Def.Env)
	}
	wantArgs := []string{"-y", "pkg@2.0.0", "fixed", "{tenant}/x/{loose}", "--token", "${SRV_TOKEN}", "--flag"}
	if len(server.Def.Args) != len(wantArgs) {
		t.Fatalf("args = %v, want %v (omitted=%+v)", server.Def.Args, wantArgs, server.OmittedOptionals)
	}
	for i := range wantArgs {
		if server.Def.Args[i] != wantArgs[i] {
			t.Errorf("arg %d = %q want %q", i, server.Def.Args[i], wantArgs[i])
		}
	}
	if len(server.OmittedOptionals) != 2 {
		t.Fatalf("omitted = %+v", server.OmittedOptionals)
	}
	omitted := map[string]OptionalUse{}
	for _, item := range server.OmittedOptionals {
		omitted[item.Name] = item
	}
	if item, ok := omitted["SRV_MODE"]; !ok || strings.Join(item.Choices, ",") != "fast,slow" {
		t.Errorf("mode omitted = %+v", omitted)
	}
	if item, ok := omitted["SRV_DIR"]; !ok || item.Used[0] != "args" {
		t.Errorf("dir omitted = %+v", omitted)
	}
	if len(server.RepeatedArgs) != 0 {
		t.Errorf("omitted repeated arg was reported: %v", server.RepeatedArgs)
	}
	vars := map[string]VarUse{}
	for _, item := range server.Vars {
		vars[item.Name] = item
	}
	if v := vars["SRV_API_KEY"]; v.Suggested != "" || !v.Secret {
		t.Errorf("API_KEY var = %+v", v)
	}
	if v := vars["PUBLIC_MODE"]; v.Suggested != "api-value" || v.Secret {
		t.Errorf("PUBLIC_MODE var = %+v", v)
	}
	if v := vars["SECRET"]; v.Suggested != "" || !v.Secret || len(v.Choices) != 0 {
		t.Errorf("SECRET var = %+v", v)
	}
	if v := vars["COLOR"]; strings.Join(v.Choices, ",") != "blue,red" {
		t.Errorf("COLOR choices = %+v", v)
	}

	// Headers: bearer template, single template, full header, suggestions, full header notice.
	remoteInput := `{
  "name":"io.example/remote",
  "remotes":[{
    "type":"streamable-http",
    "url":"https://api.example.com/{region}",
    "variables":{"region":{"default":"eu","choices":["eu","us"],"isRequired":false}},
    "headers":[
      {"name":"Authorization","value":"Bearer {api_key}","isSecret":true,"isRequired":true,"variables":{"api_key":{"isSecret":true,"isRequired":true}}},
      {"name":"X-Ref","value":"{ref}" ,"variables":{"ref":{"default":"r1","isRequired":true,"isSecret":false}}},
      {"name":"X-Full","value":"plain value","isRequired":true},
      {"name":"X-Comp","value":"pre-{part}","variables":{"part":{"isRequired":true}}},
      {"name":"X-Opt","default":"d1","choices":["d1","d2"]},
      {"name":"X-Secret","value":"__TOKEN__","isRequired":true}
    ]
  }]
}`
	remoteInput = strings.ReplaceAll(remoteInput, "__TOKEN__", "sk-"+"inventedHeader1234")
	remote, err := parseServerJSONInput(t, remoteInput, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rdef := remote.Servers[0].Def
	if rdef.URL != "https://api.example.com/${REMOTE_REGION}" {
		t.Errorf("url = %q", rdef.URL)
	}
	if rdef.Headers["Authorization"] != "Bearer ${REMOTE_API_KEY}" || rdef.Headers["X-Ref"] != "${REMOTE_REF}" ||
		rdef.Headers["X-Full"] != "${REMOTE_X_FULL}" || rdef.Headers["X-Comp"] != "${REMOTE_X_COMP}" ||
		rdef.Headers["X-Opt"] != "" || rdef.Headers["X-Secret"] != "${REMOTE_X_SECRET}" {
		t.Errorf("headers = %+v", rdef.Headers)
	}
	if len(remote.Servers[0].OmittedOptionals) != 1 || remote.Servers[0].OmittedOptionals[0].Name != "REMOTE_X_OPT" {
		t.Errorf("omitted = %+v", remote.Servers[0].OmittedOptionals)
	}
	rvars := map[string]VarUse{}
	for _, item := range remote.Servers[0].Vars {
		rvars[item.Name] = item
	}
	if !rvars["REMOTE_X_FULL"].FullHeader || rvars["REMOTE_X_FULL"].Suggested != "plain value" {
		t.Errorf("X-Full var = %+v", rvars["REMOTE_X_FULL"])
	}
	if !rvars["REMOTE_X_COMP"].FullHeader || rvars["REMOTE_X_COMP"].Suggested != "pre-{part}" {
		t.Errorf("X-Comp var = %+v", rvars["REMOTE_X_COMP"])
	}
	if rvars["REMOTE_API_KEY"].Suggested != "" || !rvars["REMOTE_API_KEY"].Secret {
		t.Errorf("bearer var = %+v", rvars["REMOTE_API_KEY"])
	}
	if rvars["REMOTE_X_SECRET"].Suggested != "" {
		t.Errorf("secret header leaked suggestion: %+v", rvars["REMOTE_X_SECRET"])
	}
	for _, item := range remote.Servers[0].Vars {
		if strings.Contains(item.Suggested, "inventedHeader1234") {
			t.Errorf("secret leaked in suggestion")
		}
	}
	// Choices on URL variable.
	for _, item := range remote.Servers[0].Vars {
		if item.Name == "REMOTE_REGION" && strings.Join(item.Choices, ",") != "eu,us" {
			t.Errorf("region choices = %+v", item)
		}
	}
	// Optional URL variable is included without asking; only X-Opt is asked.
	asked := []string{}
	interactive, err := parseServerJSONInput(t, remoteInput, AddParseOptions{
		Interactive: true,
		AskOptional: func(q OptionalQuestion) (bool, error) {
			asked = append(asked, q.Name)
			if q.Name == "REMOTE_X_OPT" {
				return true, nil
			}
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "REMOTE_X_OPT" {
		t.Errorf("asked = %v", asked)
	}
	if interactive.Servers[0].Def.Headers["X-Opt"] != "${REMOTE_X_OPT}" {
		t.Errorf("X-Opt not included: %+v", interactive.Servers[0].Def.Headers)
	}
	if len(interactive.Servers[0].OmittedOptionals) != 0 {
		t.Errorf("omitted after include = %+v", interactive.Servers[0].OmittedOptionals)
	}
	// Template variables inside an included fixed argument are not asked.
	fixedTemplate := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"--x={v}","variables":{"v":{"isRequired":false,"default":"d"}}}]}]}`
	asked = nil
	fixed, err := parseServerJSONInput(t, fixedTemplate, AddParseOptions{
		Interactive: true,
		AskOptional: func(q OptionalQuestion) (bool, error) {
			asked = append(asked, q.Name)
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Errorf("template variable was asked: %v", asked)
	}
	if fixed.Servers[0].Def.Args[2] != "--x=${SRV_V}" {
		t.Errorf("fixed arg = %v", fixed.Servers[0].Def.Args)
	}
}

func TestServerJSONSecretsNeverLeak(t *testing.T) {
	const secret = "inventedsecret9981"
	const token = "sk-" + "inventedToken1234"
	cases := map[string]string{
		"arg":     `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"--key=` + secret + `"}]}]}`,
		"url":     `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://x/mcp?key=` + secret + `"}]}`,
		"token":   `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"` + token + `"}]}]}`,
		"envkey":  `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"` + token + `"}]}]}`,
		"argname": `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"named","name":"` + token + `"}]}]}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := parseServerJSONInput(t, input, AddParseOptions{})
			if err == nil {
				t.Fatal("expected an error")
			}
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			for key, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, token) || strings.Contains(key, secret) || strings.Contains(key, token) {
					t.Errorf("error leaked secret: %s=%q", key, value)
				}
			}
		})
	}
	// A secret in value/default suggestions reaches neither the definition nor
	// the variables, and a secret in a header value is not stored.
	input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"API_KEY","value":"` + secret + `"},{"name":"PLAIN","default":"` + token + `"}],"packageArguments":[{"type":"named","name":"--token2","default":"` + secret + `"}]}]}`
	result, err := parseServerJSONInput(t, input, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(result.Servers[0].Def)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) || strings.Contains(string(data), token) {
		t.Errorf("definition leaked secret: %s", data)
	}
	for _, v := range result.Servers[0].Vars {
		if strings.Contains(v.Suggested, secret) || strings.Contains(v.Suggested, token) ||
			strings.Contains(strings.Join(v.Choices, ","), secret) {
			t.Errorf("var leaked secret: %+v", v)
		}
	}
	headerSecret := `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://x","headers":[{"name":"Authorization","value":"Bearer ` + secret + `","isRequired":true}]}]}`
	headerResult, err := parseServerJSONInput(t, headerSecret, AddParseOptions{})
	if err != nil {
		t.Fatalf("header secret should become a reference: %v", err)
	}
	if headerResult.Servers[0].Def.Headers["Authorization"] != "${SRV_AUTHORIZATION}" {
		t.Errorf("header = %+v", headerResult.Servers[0].Def.Headers)
	}
	for _, v := range headerResult.Servers[0].Vars {
		if strings.Contains(v.Suggested, secret) {
			t.Errorf("header secret leaked in suggestion")
		}
	}
	// P26: literal assignment with shell separators is rejected with the
	// reference hint; a reference prefix is preserved whole.
	_, err = parseServerJSONInput(t, `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"API_KEY=`+secret+` orden"}]}]}`, AddParseOptions{})
	ferr := requireServerJSONError(t, err, failure.CodeMCPSecret, "error.mcp.secret.assignment")
	if ferr.Params["reference"] != "${API_KEY}" || strings.Contains(ferr.Params["server"]+ferr.Params["field"]+ferr.Params["reference"], secret) {
		t.Errorf("params = %+v", ferr.Params)
	}
	preserved, err := parseServerJSONInput(t, `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"API_KEY=${API_KEY} server"}]}]}`, AddParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if preserved.Servers[0].Def.Args[2] != "API_KEY=${API_KEY} server" {
		t.Errorf("preserved args = %v", preserved.Servers[0].Def.Args)
	}
}

func TestP26RiskyAssignmentsInAdd(t *testing.T) {
	literal := "invented literal value"
	input := `{"mcpServers":{"srv":{"command":"sh","args":["-c","API_KEY=` + literal + ` orden"]}}}`
	_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
	ferr := requireServerJSONError(t, err, failure.CodeMCPSecret, "error.mcp.secret.assignment")
	if ferr.Params["server"] != "srv" || ferr.Params["field"] != "args" || ferr.Params["reference"] != "${API_KEY}" {
		t.Errorf("params = %+v", ferr.Params)
	}
	for _, value := range ferr.Params {
		if strings.Contains(value, literal) {
			t.Errorf("error leaked value: %+v", ferr.Params)
		}
	}
	cases := []struct {
		name string
		args string
		want []string
	}{
		{"reference preserved", `["API_KEY=${API_KEY} server"]`, []string{"API_KEY=${API_KEY} server"}},
		{"flag reference preserved", `["--api-key=${KEY} server"]`, []string{"--api-key=${KEY} server"}},
		{"bearer reference preserved", `["API_KEY=Bearer ${API_KEY} server"]`, []string{"API_KEY=Bearer ${API_KEY} server"}},
		{"normal literal still converted", `["API_KEY=literal"]`, []string{"API_KEY=${SRV_API_KEY}"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseAdd(t, `{"mcpServers":{"srv":{"command":"sh","args":`+tc.args+`}}}`, AddParseOptions{})
			got := result.Servers[0].Def.Args
			if len(got) != len(tc.want) {
				t.Fatalf("args = %v, want %v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("arg %d = %q want %q", i, got[i], tc.want[i])
				}
			}
			data, err := Marshal(result.Servers[0].Def)
			if err != nil {
				t.Fatal(err)
			}
			if HasLiteralSecret(data) {
				t.Errorf("canonical definition flagged as secret: %s", data)
			}
		})
	}
}

func TestServerJSONAskOptionalErrorAndDryRunEquivalence(t *testing.T) {
	input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"X"}]}]}`
	wantErr := failure.New(failure.CodeMCPInput, "error.mcp.input.read", nil)
	_, err := parseServerJSONInput(t, input, AddParseOptions{
		Interactive: true,
		AskOptional: func(OptionalQuestion) (bool, error) { return false, wantErr },
	})
	if err != wantErr {
		t.Errorf("err = %v, want callback error", err)
	}
	// JSON/text non-interactive and dry run share the same omission behavior;
	// here we check the definition is valid JSON and no question is asked.
	result, err := parseServerJSONInput(t, input, AddParseOptions{Interactive: false})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result.Servers[0].Def)
	if err != nil || len(data) == 0 {
		t.Fatalf("definition marshal: %v", err)
	}
}
