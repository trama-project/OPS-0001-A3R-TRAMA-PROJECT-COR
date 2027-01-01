package mcp

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestCorrection2BearerMalformedLiteral(t *testing.T) {
	secret := "Zq9" + "invented"
	cases := []struct {
		name string
		arg  string
	}{
		{"double quoted empty token", `Bearer " ` + secret + `"`},
		{"single quoted empty token", `Bearer ' ` + secret + `'`},
		{"punctuation empty token", `Bearer ; ` + secret},
		{"header flag followed by literal", `curl -H "Authorization: Bearer " ` + secret},
		{"empty quotes followed by literal", `x Bearer "" ` + secret},
	}
	for _, tc := range cases {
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
		t.Run(tc.name+"/block", func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"command":"sh","args":["-c",` + jsonString(tc.arg) + `]}}}`
			_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			if ferr.Key != "error.mcp.secret" {
				t.Errorf("key = %q, want error.mcp.secret", ferr.Key)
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
			if ferr.Key != "error.mcp.secret" {
				t.Errorf("key = %q, want error.mcp.secret", ferr.Key)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) || strings.Contains(value, tc.arg) {
					t.Errorf("error leaked argument: %+v", ferr.Params)
				}
			}
		})
	}
}

func TestCorrection2BearerLiteralStillConverts(t *testing.T) {
	secret := "Zq9" + "invented"
	cases := []struct {
		name string
		arg  string
	}{
		{"bare literal", `Bearer ` + secret},
		{"quoted literal", `Bearer "` + secret + `"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"command":"sh","args":["-c",` + jsonString(tc.arg) + `]}}}`
			result := parseAdd(t, input, AddParseOptions{})
			got := result.Servers[0].Def.Args
			want := []string{"-c", "Bearer ${SRV_BEARER}"}
			if len(got) != len(want) {
				t.Fatalf("args = %v, want %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("arg %d = %q, want %q", i, got[i], want[i])
				}
			}
			data, err := Marshal(result.Servers[0].Def)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), secret) {
				t.Errorf("definition kept literal secret: %s", data)
			}
			if HasLiteralSecret(data) {
				t.Errorf("converted definition flagged as secret: %s", data)
			}
		})
	}
}

func TestCorrection2BearerReferenceNotFlagged(t *testing.T) {
	def := Definition{Format: SupportedFormat, Type: TypeLocal, Command: "sh", Args: []string{"-c", `echo "Bearer ${T}"`}}
	data, err := Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	if HasLiteralSecret(data) {
		t.Errorf("HasLiteralSecret(%s) = true, want false", data)
	}
}
