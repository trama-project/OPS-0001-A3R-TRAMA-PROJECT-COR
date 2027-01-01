package mcp

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestCorrection1P26RiskyAssignmentsRejected(t *testing.T) {
	const secret = "Zq9invented"
	cases := []struct {
		name      string
		arg       string
		wantKey   string
		reference string
	}{
		{
			name:    "literal assignment after reference",
			arg:     "API_KEY=${API_KEY} DB_PASSWORD=" + secret + " server",
			wantKey: "error.mcp.secret.assignment_mixed",
		},
		{
			name:      "empty value before space",
			arg:       "API_KEY= " + secret + " server",
			wantKey:   "error.mcp.secret.assignment",
			reference: "${API_KEY}",
		},
		{
			name:      "flag empty value before space",
			arg:       "--password= " + secret,
			wantKey:   "error.mcp.secret.assignment",
			reference: "${PASSWORD}",
		},
		{
			name:    "unknown sensitive assignment after reference",
			arg:     "API_KEY=${API_KEY};PGPASSWORD=" + secret,
			wantKey: "error.mcp.secret.assignment_mixed",
		},
		{
			name:    "bearer header after reference",
			arg:     `API_KEY=${API_KEY} curl -H "Authorization: Bearer ` + secret + `"`,
			wantKey: "error.mcp.secret.assignment_mixed",
		},
		{
			name:    "other sensitive flag after reference",
			arg:     "--token=${T} --password " + secret,
			wantKey: "error.mcp.secret.assignment_mixed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/block", func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"command":"sh","args":["-c",` + jsonString(tc.arg) + `]}}}`
			_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			if ferr.Key != tc.wantKey {
				t.Errorf("key = %q, want %q", ferr.Key, tc.wantKey)
			}
			if tc.reference != "" && ferr.Params["reference"] != tc.reference {
				t.Errorf("reference = %q, want %q", ferr.Params["reference"], tc.reference)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, tc.arg) {
					t.Errorf("error leaked argument: %+v", ferr.Params)
				}
			}
		})
		t.Run(tc.name+"/serverjson", func(t *testing.T) {
			input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":` + jsonString(tc.arg) + `}]}]}`
			_, err := parseServerJSONInput(t, input, AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			if ferr.Key != tc.wantKey {
				t.Errorf("key = %q, want %q", ferr.Key, tc.wantKey)
			}
			if tc.reference != "" && ferr.Params["reference"] != tc.reference {
				t.Errorf("reference = %q, want %q", ferr.Params["reference"], tc.reference)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, tc.arg) {
					t.Errorf("error leaked argument: %+v", ferr.Params)
				}
			}
		})
		t.Run(tc.name+"/HasLiteralSecret", func(t *testing.T) {
			def := Definition{Format: SupportedFormat, Type: TypeLocal, Command: "sh", Args: []string{"-c", tc.arg}}
			data, err := Marshal(def)
			if err != nil {
				t.Fatal(err)
			}
			if !HasLiteralSecret(data) {
				t.Errorf("HasLiteralSecret(%s) = false, want true", data)
			}
		})
	}
}

func TestCorrection1P26PreservedAndEmpty(t *testing.T) {
	preserved := []string{
		"API_KEY=${API_KEY} server",
		"API_KEY=${API_KEY} server --port 80",
		"API_KEY=${API_KEY} server --mode=true --ref=${OTHER}",
		"API_KEY=${API_KEY} echo Bearer ${TOKEN}",
		`API_KEY=${API_KEY} curl -H "Authorization: Bearer ${TOKEN}"`,
		"--token=${T} --mode=true",
	}
	for _, arg := range preserved {
		t.Run("block/"+arg, func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"command":"sh","args":["-c",` + jsonString(arg) + `]}}}`
			result := parseAdd(t, input, AddParseOptions{})
			got := result.Servers[0].Def.Args
			if len(got) != 2 || got[1] != arg {
				t.Fatalf("args = %v, want preserved %q", got, arg)
			}
			data, err := Marshal(result.Servers[0].Def)
			if err != nil {
				t.Fatal(err)
			}
			if HasLiteralSecret(data) {
				t.Errorf("preserved definition flagged as secret: %s", data)
			}
		})
		t.Run("serverjson/"+arg, func(t *testing.T) {
			input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":` + jsonString(arg) + `}]}]}`
			result, err := parseServerJSONInput(t, input, AddParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got := result.Servers[0].Def.Args
			if len(got) != 3 || got[2] != arg {
				t.Fatalf("args = %v, want preserved %q", got, arg)
			}
			data, err := Marshal(result.Servers[0].Def)
			if err != nil {
				t.Fatal(err)
			}
			if HasLiteralSecret(data) {
				t.Errorf("preserved definition flagged as secret: %s", data)
			}
		})
	}
	t.Run("lone empty value", func(t *testing.T) {
		input := `{"mcpServers":{"srv":{"command":"sh","args":["-c","API_KEY="]}}}`
		result := parseAdd(t, input, AddParseOptions{})
		if got := result.Servers[0].Def.Args; len(got) != 2 || got[1] != "API_KEY=" {
			t.Errorf("args = %v", got)
		}
		jsonInput := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"API_KEY="}]}]}`
		sj, err := parseServerJSONInput(t, jsonInput, AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got := sj.Servers[0].Def.Args; len(got) != 3 || got[2] != "API_KEY=" {
			t.Errorf("server.json args = %v", got)
		}
	})
}

func TestCorrection1ServerJSONReportsEveryFinalReference(t *testing.T) {
	t.Run("constant argument reference", func(t *testing.T) {
		input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"--config=${AWS_SECRET_ACCESS_KEY}"}]}]}`
		result, err := parseServerJSONInput(t, input, AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		server := result.Servers[0]
		if args := server.Def.Args; len(args) != 3 || args[2] != "--config=${AWS_SECRET_ACCESS_KEY}" {
			t.Fatalf("args = %v", args)
		}
		vars := map[string]VarUse{}
		for _, item := range server.Vars {
			vars[item.Name] = item
		}
		item, ok := vars["AWS_SECRET_ACCESS_KEY"]
		if !ok || !containsStringValue(item.Used, "args") {
			t.Errorf("vars = %+v, want AWS_SECRET_ACCESS_KEY used in args", server.Vars)
		}
	})
	t.Run("url fixed value reference", func(t *testing.T) {
		input := `{"name":"io.example/h","remotes":[{"type":"streamable-http","url":"https://h.example.com/{x}","variables":{"x":{"isRequired":true,"value":"${GITHUB_TOKEN}"}}}]}`
		result, err := parseServerJSONInput(t, input, AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		server := result.Servers[0]
		if server.Def.URL != "https://h.example.com/${GITHUB_TOKEN}" {
			t.Fatalf("url = %q", server.Def.URL)
		}
		vars := map[string]VarUse{}
		for _, item := range server.Vars {
			vars[item.Name] = item
		}
		item, ok := vars["GITHUB_TOKEN"]
		if !ok || !containsStringValue(item.Used, "url") {
			t.Errorf("vars = %+v, want GITHUB_TOKEN used in url", server.Vars)
		}
	})
	t.Run("template dollar reference in args", func(t *testing.T) {
		input := `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"--config=${x}","variables":{"x":{"isRequired":true}}}]}]}`
		result, err := parseServerJSONInput(t, input, AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		server := result.Servers[0]
		if args := server.Def.Args; len(args) != 3 || args[2] != "--config=${SRV_X}" {
			t.Fatalf("args = %v, want --config=${SRV_X}", args)
		}
		vars := map[string]VarUse{}
		for _, item := range server.Vars {
			vars[item.Name] = item
		}
		item, ok := vars["SRV_X"]
		if !ok || !containsStringValue(item.Used, "args") {
			t.Errorf("vars = %+v, want SRV_X used in args", server.Vars)
		}
	})
	t.Run("template dollar reference in url", func(t *testing.T) {
		input := `{"name":"io.example/h","remotes":[{"type":"streamable-http","url":"https://h.example.com/${x}","variables":{"x":{"isRequired":true}}}]}`
		result, err := parseServerJSONInput(t, input, AddParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		server := result.Servers[0]
		if server.Def.URL != "https://h.example.com/${H_X}" {
			t.Fatalf("url = %q, want https://h.example.com/${H_X}", server.Def.URL)
		}
		vars := map[string]VarUse{}
		for _, item := range server.Vars {
			vars[item.Name] = item
		}
		item, ok := vars["H_X"]
		if !ok || !containsStringValue(item.Used, "url") {
			t.Errorf("vars = %+v, want H_X used in url", server.Vars)
		}
	})
}

func jsonString(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
