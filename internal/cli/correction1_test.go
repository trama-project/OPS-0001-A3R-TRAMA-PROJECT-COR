package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCorrection1ServerJSONVariablesTextAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	_, _, run := newCLIMCPProject(t, env)
	packageJSON := `{
  "name": "io.example/vars",
  "packages": [{
    "registryType": "npm",
    "identifier": "pkg",
    "version": "1.0.0",
    "transport": {"type": "stdio"},
    "environmentVariables": [{"name": "DEMO_TOKEN", "isRequired": true, "isSecret": true}],
    "packageArguments": [{"type": "positional", "value": "--config=${AWS_SECRET_ACCESS_KEY}"}]
  }]
}`
	remoteJSON := `{
  "name": "io.example/remotevars",
  "remotes": [{
    "type": "streamable-http",
    "url": "https://h.example.com/{x}",
    "variables": {"x": {"isRequired": true, "value": "${GITHUB_TOKEN}"}}
  }]
}`
	packageFile := writeTempServerJSON(t, packageJSON)
	remoteFile := writeTempServerJSON(t, remoteJSON)

	for _, tc := range []struct {
		name    string
		file    string
		varName string
		used    string
	}{
		{"package", packageFile, "AWS_SECRET_ACCESS_KEY", "args"},
		{"remote", remoteFile, "GITHUB_TOKEN", "url"},
	} {
		t.Run(tc.name+"/text", func(t *testing.T) {
			setCLIStdin(t, false, "")
			stdout, stderr, code := run("mcp", ":add", "--file", tc.file, "--dry-run")
			if code != 0 {
				t.Fatalf("add = %q/%q/%d", stdout, stderr, code)
			}
			if strings.Contains(stdout, "needs no variables") {
				t.Errorf("output says no variables:\n%s", stdout)
			}
			if !strings.Contains(stdout, tc.varName) || !strings.Contains(stdout, "used in "+tc.used) {
				t.Errorf("output missing %s used in %s:\n%s", tc.varName, tc.used, stdout)
			}
		})
		t.Run(tc.name+"/json", func(t *testing.T) {
			setCLIStdin(t, false, "")
			stdout, stderr, code := run("--json", "mcp", ":add", "--file", tc.file, "--dry-run")
			if code != 0 || stderr != "" {
				t.Fatalf("json add = %q/%q/%d", stdout, stderr, code)
			}
			var envelope struct {
				OK   bool       `json:"ok"`
				Data mcpAddData `json:"data"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("json: %v\n%s", err, stdout)
			}
			found := false
			for _, variable := range envelope.Data.Variables {
				if variable.Name != tc.varName {
					continue
				}
				found = true
				if !containsCLIString(variable.Used, tc.used) {
					t.Errorf("used_in = %v, want %s", variable.Used, tc.used)
				}
			}
			if !found {
				t.Errorf("variables = %+v, want %s", envelope.Data.Variables, tc.varName)
			}
		})
	}

	// The package definition also reports its env variable in text and JSON.
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("--json", "mcp", ":add", "--file", packageFile, "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("json package = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"DEMO_TOKEN"`) {
		t.Errorf("json output missing DEMO_TOKEN:\n%s", stdout)
	}
}

func TestCorrection1P26MixedMessageAndNoWrite(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	const secret = "Zq9invented"
	input := `{"mcpServers":{"srv":{"command":"sh","args":["-c","API_KEY=${API_KEY} DB_PASSWORD=` + secret + ` server"]}}}`
	setCLIStdin(t, false, input)
	stdout, stderr, code := run("mcp", ":add")
	if code != 1 {
		t.Fatalf("add = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Errorf("output leaked secret: %q/%q", stdout, stderr)
	}
	if strings.Contains(stderr, "instead of the value") {
		t.Errorf("mixed rejection suggests replacing the reference: %q", stderr)
	}
	if !strings.Contains(stderr, "split") || !strings.Contains(stderr, "reference") {
		t.Errorf("mixed rejection message = %q", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json")); !os.IsNotExist(err) {
		t.Error("rejected input wrote a file")
	}
}

func TestCorrection1MultipleOptionsMessage(t *testing.T) {
	env := v2CLIEnv(t)
	_, _, run := newCLIMCPProject(t, env)
	input := `{
  "name": "io.example/hybrid",
  "packages": [{"registryType": "npm", "identifier": "pkg", "version": "1.0.0", "transport": {"type": "stdio"}}],
  "remotes": [{"type": "streamable-http", "url": "https://api.example.com/mcp"}]
}`
	file := writeTempServerJSON(t, input)
	setCLIStdin(t, false, "")
	stdout, stderr, code := run("mcp", ":add", "--file", file)
	if code != 1 {
		t.Fatalf("add = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stderr, "--name") {
		t.Errorf("multiple options message still suggests --name: %q", stderr)
	}
	if !strings.Contains(stderr, "terminal") || !strings.Contains(stderr, "npm pkg@1.0.0") ||
		!strings.Contains(stderr, "streamable-http api.example.com") {
		t.Errorf("multiple options message = %q", stderr)
	}
}

func containsCLIString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
