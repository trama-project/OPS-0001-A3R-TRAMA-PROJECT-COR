package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
)

func goldenDefinitions() []Definition {
	return []Definition{{
		Name:    "db",
		Format:  formatid.Legacy(2),
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"-y", "server"},
		Env:     map[string]string{"DB_HOST": "${DB_HOST}"},
		OpenCode: map[string]json.RawMessage{
			"enabled": json.RawMessage(`false`),
			"oauth":   json.RawMessage(`{"clientId":"${OAUTH_CLIENT_ID}","clientSecret":"${OAUTH_CLIENT_SECRET}","scope":"read write"}`),
		},
	}, {
		Name:    "remote",
		Format:  formatid.Legacy(2),
		Type:    TypeRemote,
		URL:     "https://${USER}:${PASS}@example.com/mcp",
		Headers: map[string]string{"Authorization": "${TOKEN}"},
	}}
}

func TestGoldenTranslations(t *testing.T) {
	defs := goldenDefinitions()
	linux, err := RenderClaude(defs, Options{GOOS: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	windows, err := RenderClaude(defs, Options{
		GOOS:     "windows",
		LookPath: func(string) (string, error) { return `C:\nodejs\npx.cmd`, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := RenderOpenCode(defs, Options{})
	if err != nil {
		t.Fatal(err)
	}
	v1, err := RenderOpenCode(defs, Options{OpenCodeMajor: 1})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		file string
		got  []byte
	}{
		{"claude-linux.json", linux},
		{"claude-windows.json", windows},
		{"opencode-v2.json", append(v2, '\n')},
		{"opencode-v1.json", append(v1, '\n')},
	}
	for _, item := range cases {
		want, err := os.ReadFile(filepath.Join("testdata", item.file))
		if err != nil {
			t.Fatalf("%s: %v", item.file, err)
		}
		if string(item.got) != string(want) {
			t.Errorf("%s:\n got: %s\nwant: %s", item.file, item.got, want)
		}
	}
}
