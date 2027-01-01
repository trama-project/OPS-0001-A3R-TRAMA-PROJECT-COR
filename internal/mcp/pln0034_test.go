package mcp

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestPln0034FalsePositivesAccepted(t *testing.T) {
	cases := map[string]string{
		"denied flag no-auth":     `["--no-auth","srv"]`,
		"denied flag no-password": `["--no-password","db"]`,
		"auth none":               `["--auth","none"]`,
		"token file":              `["--token-file","/x"]`,
		"auth type":               `["--auth-type","oauth"]`,
		"key path":                `["--key-path","./k"]`,
		"api key reference":       `["--api-key","${API_KEY}"]`,
		"use auth short flag":     `["--use-auth","-v"]`,
		"task runner server":      `["task-runner-server"]`,
		"dir placeholder":         `["--dir","<path>"]`,
		"bearer reference":        `["Bearer ${T}"]`,
		"auth json boolean":       `["{\"auth\":true}"]`,
		"quoted double reference": `["-c","API_KEY=\"${API_KEY}\" tool"]`,
		"quoted single reference": `["-c","API_KEY='${API_KEY}' tool"]`,
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			result := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","args":`+args+`}}}`, AddParseOptions{})
			if len(result.Servers) != 1 {
				t.Fatalf("servers = %+v", result.Servers)
			}
			if len(result.Servers[0].PlaceholderVars) > 0 {
				t.Errorf("unexpected placeholder warnings: %v", result.Servers[0].PlaceholderVars)
			}
			data, err := Marshal(result.Servers[0].Def)
			if err != nil {
				t.Fatal(err)
			}
			if HasLiteralSecret(data) {
				t.Errorf("accepted definition flagged as secret: %s", data)
			}
		})
	}
	// Command values are accepted too.
	for _, command := range []string{"srv --no-auth srv", "srv --use-auth -v", "task-runner-server"} {
		input := `{"mcpServers":{"srv":{"command":` + jsonString(command) + `}}}`
		if _, err := ParseAdd(rawInput(t, input), AddParseOptions{}); err != nil {
			t.Errorf("command %q rejected: %v", command, err)
		}
	}
}

func TestPln0034PlaceholdersSubstituted(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		want     []string
		gone     string
		wantVars []string
	}{
		{
			name:     "flag token marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","sk-your-key"]}}}`,
			want:     []string{"--api-key", "${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "flag angle marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["--token","<token>"]}}}`,
			want:     []string{"--token", "${SRV_TOKEN}"},
			gone:     "<token>",
			wantVars: []string{"SRV_TOKEN"},
		},
		{
			name:     "flag password marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["--password","changeme"]}}}`,
			want:     []string{"--password", "${SRV_PASSWORD}"},
			gone:     "changeme",
			wantVars: []string{"SRV_PASSWORD"},
		},
		{
			name:     "equals flag marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["--api-key=your-api-key"]}}}`,
			want:     []string{"--api-key=${SRV_API_KEY}"},
			gone:     "your-api-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "ghp marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["ghp_xxxxxxxxxxxx"]}}}`,
			want:     []string{"${SRV_API_KEY}"},
			gone:     "ghp_xxxxxxxxxxxx",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "connection marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["Server=x;Password=changeme;"]}}}`,
			want:     []string{"Server=x;Password=${PASSWORD};"},
			gone:     "changeme",
			wantVars: []string{"PASSWORD"},
		},
		{
			name:     "json text marker",
			input:    `{"mcpServers":{"srv":{"command":"npx","args":["{\"password\":\"changeme\"}"]}}}`,
			want:     []string{`{"password":"${PASSWORD}"}`},
			gone:     "changeme",
			wantVars: []string{"PASSWORD"},
		},
		{
			name:     "url path marker",
			input:    `{"mcpServers":{"srv":{"url":"https://example.com/sk-your-key"}}}`,
			want:     []string{"https://example.com/${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "url query marker",
			input:    `{"mcpServers":{"srv":{"url":"https://example.com/mcp?token=sk-your-key"}}}`,
			want:     []string{"https://example.com/mcp?token=${SRV_TOKEN}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_TOKEN"},
		},
		{
			name:     "url query word marker",
			input:    `{"mcpServers":{"srv":{"url":"https://example.com/mcp?api_key=your-api-key"}}}`,
			want:     []string{"https://example.com/mcp?api_key=${SRV_API_KEY}"},
			gone:     "your-api-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "sh c marker",
			input:    `{"mcpServers":{"srv":{"command":"sh","args":["-c","srv --api-key sk-your-key"]}}}`,
			want:     []string{"srv --api-key ${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "command flag marker",
			input:    `{"mcpServers":{"srv":{"command":"srv --api-key sk-your-key"}}}`,
			want:     []string{"srv --api-key ${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "serverjson positional marker",
			input:    `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"positional","value":"sk-your-key"}]}]}`,
			want:     []string{"${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "serverjson named marker",
			input:    `{"name":"io.example/srv","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"packageArguments":[{"type":"named","name":"--api-key","value":"sk-your-key"}]}]}`,
			want:     []string{"--api-key", "${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
		{
			name:     "serverjson remote marker",
			input:    `{"name":"io.example/srv","remotes":[{"type":"streamable-http","url":"https://example.com/sk-your-key"}]}`,
			want:     []string{"https://example.com/${SRV_API_KEY}"},
			gone:     "sk-your-key",
			wantVars: []string{"SRV_API_KEY"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseAdd(t, tc.input, AddParseOptions{})
			server := result.Servers[0]
			data, err := Marshal(server.Def)
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if strings.Contains(text, tc.gone) {
				t.Errorf("written definition kept marker %q: %s", tc.gone, text)
			}
			fields := append([]string{server.Def.Command, server.Def.URL}, server.Def.Args...)
			for _, want := range tc.want {
				found := false
				for _, field := range fields {
					if field == want || strings.Contains(field, want) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("definition %v missing %q", fields, want)
				}
			}
			for _, wantVar := range tc.wantVars {
				found := false
				for _, name := range server.PlaceholderVars {
					if name == wantVar {
						found = true
					}
				}
				if !found {
					t.Errorf("PlaceholderVars = %v, want %s", server.PlaceholderVars, wantVar)
				}
			}
			refs := placeholderRefs(server.Def)
			for _, name := range server.PlaceholderVars {
				if !refs[name] {
					t.Errorf("PlaceholderVars names %q not referenced by final definition %v", name, refs)
				}
			}
			if HasLiteralSecret(data) {
				t.Errorf("substituted definition flagged as secret: %s", text)
			}
		})
	}
}

func TestPln0034NonPlaceholdersStillDetected(t *testing.T) {
	token := "sk-your-A1b2C3d4"
	random := "ghp_" + strings.Repeat("A1b2C3d4e5", 4)[:36]
	for name, marker := range map[string]string{
		"sk non-vocabulary": token,
		"ghp random":        random,
	} {
		t.Run(name+"/args", func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"command":"npx","args":["--api-key",` + jsonString(marker) + `]}}}`
			_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
			ferr := requireAddCode(t, err, failure.CodeMCPSecret)
			for _, value := range ferr.Params {
				if strings.Contains(value, marker) {
					t.Errorf("error leaked marker: %+v", ferr.Params)
				}
			}
		})
		t.Run(name+"/url", func(t *testing.T) {
			input := `{"mcpServers":{"srv":{"url":"https://example.com/" + ` + jsonString(marker) + `}}` + `}`
			// Build explicitly to avoid escaping mistakes in the template.
			input = `{"mcpServers":{"srv":{"url":"https://example.com/` + marker + `"}}}`
			_, err := ParseAdd(rawInput(t, input), AddParseOptions{})
			requireAddCode(t, err, failure.CodeMCPSecret)
		})
	}
	t.Run("hunter2 still converted", func(t *testing.T) {
		result := parseAdd(t, `{"mcpServers":{"srv":{"command":"npx","args":["--api-key","hunter2"]}}}`, AddParseOptions{})
		if got := result.Servers[0].Def.Args; len(got) != 2 || got[1] != "${SRV_API_KEY}" {
			t.Errorf("args = %v", got)
		}
		for _, name := range result.Servers[0].PlaceholderVars {
			if name == "SRV_API_KEY" {
				t.Error("literal hunter2 emitted a placeholder warning")
			}
		}
	})
}
