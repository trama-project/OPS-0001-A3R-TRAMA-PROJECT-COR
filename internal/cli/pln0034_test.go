package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPln0034AddPlaceholdersTextAndJSON(t *testing.T) {
	markers := []string{"sk-your-key", "<token>", "changeme", "your-api-key", "ghp_xxxxxxxxxxxx"}
	input := `{
  "mcpServers": {
    "a": {"command":"npx","args":["--api-key","sk-your-key"]},
    "b": {"command":"npx","args":["--token","<token>"]},
    "c": {"command":"npx","args":["--password","changeme"]},
    "d": {"command":"npx","args":["--api-key=your-api-key"]},
    "e": {"command":"npx","args":["ghp_xxxxxxxxxxxx"]},
    "f": {"command":"npx","args":["Server=x;Password=changeme;"]},
    "g": {"command":"npx","args":["{\"password\":\"changeme\"}"]},
    "h": {"url":"https://example.com/sk-your-key"},
    "i": {"url":"https://example.com/mcp?token=sk-your-key"},
    "j": {"command":"sh","args":["-c","srv --api-key sk-your-key"]}
  }
}`
	for _, mode := range []string{"text", "json"} {
		t.Run(mode, func(t *testing.T) {
			env := v2CLIEnv(t)
			_, root, run := newCLIMCPProject(t, env)
			setCLIStdin(t, false, input)
			var args []string
			if mode == "json" {
				args = []string{"--json", "mcp", ":add"}
			} else {
				args = []string{"mcp", ":add"}
			}
			stdout, stderr, code := run(args...)
			if code != 0 {
				t.Fatalf("mcp :add = %q/%q/%d", stdout, stderr, code)
			}
			for _, marker := range markers {
				if strings.Contains(stdout+stderr, marker) {
					t.Errorf("output leaked marker %q: %q/%q", marker, stdout, stderr)
				}
			}
			if mode == "text" {
				if !strings.Contains(stderr, "placeholder marker converted") && !strings.Contains(stderr, "marcador de ejemplo convertido") {
					t.Errorf("text add lacks placeholder warning: %q/%q", stdout, stderr)
				}
			} else {
				var envelope struct {
					OK       bool          `json:"ok"`
					Warnings []jsonWarning `json:"warnings"`
				}
				if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
					t.Fatal(err)
				}
				found := false
				for _, w := range envelope.Warnings {
					if w.Code == "W_MCP_PLACEHOLDER" {
						found = true
						for _, value := range w.Params {
							for _, marker := range markers {
								if strings.Contains(value, marker) {
									t.Errorf("json warning leaked marker: %+v", w)
								}
							}
						}
					}
				}
				if !found {
					t.Errorf("json warnings = %+v", envelope.Warnings)
				}
			}
			err := filepath.WalkDir(filepath.Join(root, "loom"), func(p string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				data, readErr := os.ReadFile(p)
				if readErr != nil {
					return readErr
				}
				for _, marker := range markers {
					if strings.Contains(string(data), marker) {
						t.Errorf("%s leaked marker %q", p, marker)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPln0034ListAndShowNeverPrintQuotedOrHeaderSecrets(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secret = "inventedCliMask9981"
	cases := map[string]map[string]any{
		"cmd-flag-double":   {"format": "cherenkov-1", "type": "local", "command": `tool --api-key "` + secret + `"`},
		"cmd-flag-single":   {"format": "cherenkov-1", "type": "local", "command": `tool --api-key='` + secret + `'`},
		"cmd-env-double":    {"format": "cherenkov-1", "type": "local", "command": `API_KEY="` + secret + `" tool`},
		"cmd-env-single":    {"format": "cherenkov-1", "type": "local", "command": `API_KEY='` + secret + `' tool`},
		"arg-h-single":      {"format": "cherenkov-1", "type": "local", "command": "sh", "args": []string{"-c", `curl -H 'X-Api-Key: ` + secret + `' x`}},
		"arg-h-double":      {"format": "cherenkov-1", "type": "local", "command": "sh", "args": []string{"-c", `curl -H "Authorization: ` + secret + `" x`}},
		"arg-header-single": {"format": "cherenkov-1", "type": "local", "command": "sh", "args": []string{"-c", `curl --header 'X-Api-Key: ` + secret + `' x`}},
		"cmd-sh-h":          {"format": "cherenkov-1", "type": "local", "command": `sh -H X-Api-Key: ` + secret},
		"cmd-sh-heq":        {"format": "cherenkov-1", "type": "local", "command": `sh -H=X-Api-Key: ` + secret},
	}
	for name, def := range cases {
		data, err := json.Marshal(def)
		if err != nil {
			t.Fatal(err)
		}
		writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/"+name+".json", string(data))
	}
	for _, args := range [][]string{{"mcp", ":list"}, {"--json", "mcp", ":list"}} {
		stdout, stderr, code := run(args...)
		if code != 0 {
			t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
		}
		if strings.Contains(stdout+stderr, secret) {
			t.Errorf("%v leaked secret", args)
		}
	}
	for name := range cases {
		for _, args := range [][]string{{"mcp", ":show", name}, {"--json", "mcp", ":show", name}} {
			stdout, stderr, code := run(args...)
			if code != 0 {
				t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
			}
			if strings.Contains(stdout+stderr, secret) {
				t.Errorf("%v leaked secret", args)
			}
		}
	}
}

func TestPln0034ListDoctorAndShowNeverShowSecrets(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secret = "sk-invented-cli-5512"
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/srv.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?token=`+secret+`"}`)

	stdout, stderr, code := run("mcp", ":list")
	if code != 0 {
		t.Fatalf("mcp :list = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Errorf("text mcp :list leaked secret: %q/%q", stdout, stderr)
	}
	if !strings.Contains(stderr, "literal secret") && !strings.Contains(stderr, "secreto literal") {
		t.Errorf("text mcp :list lacks warning: %q", stderr)
	}
	stdout, stderr, code = run("--json", "mcp", ":list")
	if code != 0 || stderr != "" {
		t.Fatalf("json mcp :list = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, secret) {
		t.Errorf("json mcp :list leaked secret: %s", stdout)
	}
	var envelope struct {
		OK       bool          `json:"ok"`
		Data     []mcpData     `json:"data"`
		Warnings []jsonWarning `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range envelope.Warnings {
		if w.Code == "W_MCP_SECRET" {
			found = true
		}
	}
	if !found {
		t.Errorf("json warnings = %+v", envelope.Warnings)
	}
	for _, item := range envelope.Data {
		if item.Name == "srv" && len(item.Agents) != 0 {
			t.Errorf("json mcp :list agents = %v", item.Agents)
		}
	}

	stdout, stderr, code = run("project", ":doctor")
	if code != 0 {
		t.Fatalf("project :doctor = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Errorf("text doctor leaked secret: %q/%q", stdout, stderr)
	}
	stdout, stderr, code = run("--json", "project", ":doctor")
	if code != 0 || stderr != "" {
		t.Fatalf("json doctor = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, secret) {
		t.Errorf("json doctor leaked secret: %s", stdout)
	}
	var doctorEnv struct {
		Data doctorData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &doctorEnv); err != nil {
		t.Fatal(err)
	}
	found = false
	for _, finding := range doctorEnv.Data.Findings {
		if finding.Code == "W_MCP_SECRET" {
			found = true
		}
	}
	if !found {
		t.Errorf("doctor findings = %+v", doctorEnv.Data.Findings)
	}

	for _, args := range [][]string{{"mcp", ":show", "srv"}, {"--json", "mcp", ":show", "srv"}} {
		stdout, stderr, code = run(args...)
		if code != 0 {
			t.Fatalf("%v = %q/%q/%d", args, stdout, stderr, code)
		}
		if strings.Contains(stdout+stderr, secret) {
			t.Errorf("%v leaked secret", args)
		}
	}
}
