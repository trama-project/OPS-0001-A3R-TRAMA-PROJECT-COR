package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func formatTestEnv(t *testing.T) (func(string) string, string) {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"),
		[]byte("[user]\n\tname = Trama Format\n\temail = format@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cfg := t.TempDir()
	return envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg}), cfg
}

func unknownFormatContent(t *testing.T, original []byte) []byte {
	t.Helper()
	re := regexp.MustCompile(`"format":\s*("[^"]*"|-?[0-9]+)`)
	if !re.Match(original) {
		t.Fatalf("content has no format: %s", original)
	}
	return re.ReplaceAll(original, []byte(`"format": "casimir-1"`))
}

func TestUnknownFamilyStopsEveryFileWithoutChanges(t *testing.T) {
	skipShort(t)

	cases := []struct {
		name      string
		rel       string
		create    string
		supported string
		args      []string
	}{
		{
			name:      "state",
			rel:       ".trama/state.json",
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
		{
			name:      "manifest",
			rel:       "loom/loom.json",
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
		{
			name:      "knowledge",
			rel:       "loom/knowledge/main/knowledge.json",
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
		{
			name:      "pointer",
			rel:       "repos/api/.trama-loomref.json",
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
		{
			name:      "mcp",
			rel:       "loom/knowledge/main/mcp/unknown.json",
			create:    `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp"}`,
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
		{
			name:      "ledger",
			rel:       "loom/knowledge/main/context/imported/ledger.json",
			create:    `{"format":"casimir-1","entries":[]}`,
			supported: "cherenkov-1",
			args:      []string{"project", ":status"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := formatTestEnv(t)
			_, root, run := newCLIMCPProject(t, env)
			path := filepath.Join(root, filepath.FromSlash(tc.rel))
			if tc.create != "" {
				writeCLIFile(t, root, tc.rel, tc.create)
			} else {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, unknownFormatContent(t, data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			stdout, stderr, code := run(tc.args...)
			want := errLine(i18n.T("en", "error.format.family_unknown", map[string]string{
				"file": path, "found": "casimir-1", "family": "casimir", "supported": tc.supported,
			}))
			if code != 1 || stderr != want {
				t.Errorf("%v = stdout %q / stderr %q / code %d, want stderr %q code 1", tc.args, stdout, stderr, code, want)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Errorf("%s changed after the command", path)
			}
		})
	}
}

func TestUnknownFamilyConfigIsIgnoredAndReported(t *testing.T) {
	env, cfgDir := formatTestEnv(t)
	dir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := config.Path(dir)
	content := []byte(`{"format":"casimir-1","lang":"es"}`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = cfgDir

	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	reason := i18n.T("en", "cli.config.reason.format_newer", map[string]string{
		"found": "casimir-1", "supported": "cherenkov-1",
	})
	warning := warnLine(i18n.T("en", "cli.config.ignored", map[string]string{
		"file": path, "reason": reason,
	}))
	wantErr := errLine(i18n.T("en", "error.format.family_unknown", map[string]string{
		"file": path, "found": "casimir-1", "family": "casimir", "supported": "cherenkov-1",
	}))

	stdout, stderr, code := run("config", ":lang")
	if code != 0 || !strings.Contains(stdout, "language: ") || stderr != warning {
		t.Errorf("config :lang = %q/%q/%d, want ignored warning", stdout, stderr, code)
	}

	stdout, stderr, code = run("config", ":lang", "en")
	if code != 1 || stdout != "" || stderr != warning+wantErr {
		t.Errorf("config :lang en = %q/%q/%d, want %q code 1", stdout, stderr, code, warning+wantErr)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, after) {
		t.Error("config.json changed after config :lang en")
	}
}

func TestUnknownFamilyProjectMigrate(t *testing.T) {
	skipShort(t)
	env, _ := formatTestEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	if stdout, stderr, code := run("loom", ":push"); code != 0 {
		t.Fatalf("loom :push = %q/%q/%d", stdout, stderr, code)
	}
	path := filepath.Join(root, ".trama", "state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, unknownFormatContent(t, data), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run("--json", "project", ":migrate", "--dry-run")
	if code != 1 || stderr != "" {
		t.Fatalf("project :migrate = %q/%q/%d, want E_FORMAT_NEWER", stdout, stderr, code)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code   string            `json:"code"`
			Params map[string]string `json:"params"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if envelope.OK || envelope.Error.Code != "E_FORMAT_NEWER" || envelope.Error.Params["family"] != "casimir" {
		t.Errorf("envelope = %+v", envelope)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("state.json changed after project :migrate")
	}
}

func TestProjectMigrateJSONFromToAreText(t *testing.T) {
	skipShort(t)
	env, _ := formatTestEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	downgradeLoomManifest(t, loom)
	if stdout, stderr, code := run("loom", ":push"); code != 0 {
		t.Fatalf("loom :push = %q/%q/%d", stdout, stderr, code)
	}

	stdout, stderr, code := run("--json", "project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("project :migrate --json = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Files []struct {
				Kind string `json:"kind"`
				Path string `json:"path"`
				From any    `json:"from"`
				To   any    `json:"to"`
			} `json:"files"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || len(envelope.Data.Files) == 0 {
		t.Fatalf("envelope = %+v", envelope)
	}
	found := false
	for _, file := range envelope.Data.Files {
		if file.Kind != "loom" {
			continue
		}
		found = true
		from, okFrom := file.From.(string)
		to, okTo := file.To.(string)
		if !okFrom || !okTo || from != "-1" || to != "cherenkov-1" {
			t.Errorf("manifest migration from/to = %#v/%#v, want text -1/cherenkov-1", file.From, file.To)
		}
	}
	if !found {
		t.Errorf("manifest migration missing: %+v", envelope.Data.Files)
	}
}

func TestMCPFormatReasonMessages(t *testing.T) {
	env, _ := formatTestEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	writeCLIFile(t, loom, "knowledge/main/mcp/quoted.json",
		`{"format":"1","type":"remote","url":"https://example.com/mcp"}`)
	writeCLIFile(t, loom, "knowledge/main/mcp/zero.json",
		`{"format":0,"type":"remote","url":"https://example.com/mcp"}`)
	writeCLIFile(t, loom, "knowledge/main/mcp/absent.json",
		`{"type":"remote","url":"https://example.com/mcp"}`)

	stdout, stderr, code := run("--json", "mcp", ":list")
	if code != 0 || stderr != "" {
		t.Fatalf("mcp :list = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK       bool `json:"ok"`
		Warnings []struct {
			Code   string            `json:"code"`
			Params map[string]string `json:"params"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	reasons := map[string]string{}
	for _, warning := range envelope.Warnings {
		if warning.Code == "W_MCP_INVALID" {
			reasons[warning.Params["name"]] = warning.Params["reason"]
		}
	}
	if reasons["quoted"] != `invalid value for "format"` {
		t.Errorf("quoted reason = %q, want invalid value for \"format\"", reasons["quoted"])
	}
	if reasons["zero"] != "missing format" || reasons["absent"] != "missing format" {
		t.Errorf("reasons = %v, want missing format for zero and absent", reasons)
	}
}
