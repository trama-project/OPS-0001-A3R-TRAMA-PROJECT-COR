package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func v2CLIEnv(t *testing.T) func(string) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })
	cfg := t.TempDir()
	return envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
}

func TestMCPLinkWarningsTextAndJSON(t *testing.T) {
	env := v2CLIEnv(t)
	oldMajor := mcpOpenCodeMajor
	mcpOpenCodeMajor = func() int { return 1 }
	t.Cleanup(func() { mcpOpenCodeMajor = oldMajor })
	const present = "TRAMA_TEST_PLN0028_PRESENT"
	const missing = "TRAMA_TEST_PLN0028_MISSING"
	const secret = "invented-env-value-json-1192"
	t.Setenv(present, secret)
	if _, ok := os.LookupEnv(missing); ok {
		t.Skip("test variable is already defined in the environment")
	}

	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/r1.json", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/mcp?x=${`+present+`}",
  "headers": {"Authorization": "Bearer ${`+present+`}", "X-Missing": "${`+missing+`}"},
  "oauth": {"clientId": "id", "authServerMetadataUrl": "https://auth.example.com/meta"},
  "opencode": {"timeout": {"startup": 1000, "catalog": 2000}}
}`)
	if stdout, stderr, code := run("agent", ":add", "opencode"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}

	stdout, stderr, code := run("project", ":link")
	if code != 0 {
		t.Fatalf("project :link = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{missing, "r1", "oauth.authServerMetadataUrl", "opencode.timeout"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("text warning missing %q: %q", want, stderr)
		}
	}
	if strings.Count(stderr, missing) != 1 {
		t.Errorf("missing variable warning repeated: %q", stderr)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Errorf("text output leaked the environment value")
	}

	stdout, stderr, code = run("--json", "project", ":link")
	if code != 0 || stderr != "" {
		t.Fatalf("--json project :link = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, secret) {
		t.Errorf("json output leaked the environment value: %s", stdout)
	}
	var envelope struct {
		OK       bool          `json:"ok"`
		Warnings []jsonWarning `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK {
		t.Fatalf("envelope not ok: %s", stdout)
	}
	counts := map[string]int{}
	for _, warning := range envelope.Warnings {
		counts[warning.Code+":"+warning.Params["option"]+":"+warning.Params["var"]]++
		if strings.Contains(warning.Message, secret) {
			t.Errorf("json warning leaked value: %+v", warning)
		}
	}
	if counts["W_MCP_VAR_MISSING::"+missing] != 1 {
		t.Errorf("json warnings = %+v", envelope.Warnings)
	}
	if counts["W_MCP_OPTION_UNSUPPORTED:oauth.authServerMetadataUrl:"] != 1 ||
		counts["W_MCP_OPTION_UNSUPPORTED:opencode.timeout:"] != 1 {
		t.Errorf("json option warnings = %+v", envelope.Warnings)
	}

	err := filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(data), secret) {
			t.Errorf("%s contains the environment value", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestImportMCPWarningsJSONNoValues(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	secret := "invented-import-secret-2231"
	writeCLIFile(t, filepath.Join(root, "repos", "api"), ".mcp.json", `{
  "mcpServers": {
    "srv": {
      "command": "npx",
      "args": ["--x=${VAR:-`+secret+`}"],
      "weird": "`+secret+`"
    },
    "gone": {"command": "npx", "cwd": "/tmp"}
  }
}`)
	stdout, stderr, code := run("--json", "knowledge", ":import", "--from", "repo", "--clean", "no", "api")
	if code != 0 {
		t.Fatalf("import = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Errorf("import output leaked value: %q/%q", stdout, stderr)
	}
	var envelope struct {
		OK       bool          `json:"ok"`
		Warnings []jsonWarning `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	found := map[string]bool{}
	for _, warning := range envelope.Warnings {
		found[warning.Code] = true
		for _, value := range warning.Params {
			if strings.Contains(value, secret) {
				t.Errorf("warning leaked value: %+v", warning)
			}
		}
	}
	for _, code := range []string{"W_IMPORT_MCP_DEFAULT", "W_IMPORT_MCP_FIELD", "W_IMPORT_MCP_SKIPPED"} {
		if !found[code] {
			t.Errorf("missing warning %s in %+v", code, envelope.Warnings)
		}
	}
}
