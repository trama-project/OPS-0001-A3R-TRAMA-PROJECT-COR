package ops_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func mcpV2Project(t *testing.T, r gitx.Runner) string {
	t.Helper()
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	return root
}

func TestMCPLinkWarnsMissingVarAndV1Options(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root := mcpV2Project(t, r)
	secret := "invented-env-value-7c21"
	t.Setenv("PRESENT_VAR", secret)
	writeMCP(t, root, "srv", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--value=${MISSING_VAR}"],
  "env": {"OK": "${PRESENT_VAR}"}
}`)
	writeMCP(t, root, "r1", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/mcp",
  "oauth": {"clientId": "id", "scope": "read", "callbackPort": 8080, "authServerMetadataUrl": "https://auth.example.com/meta"},
  "opencode": {"timeout": {"startup": 1000, "catalog": 2000}}
}`)
	confirm := func(mcp.TrustRequest) (bool, error) { return true, nil }
	present := func(name string) bool { return name == "PRESENT_VAR" }
	mcpOpts := ops.MCPOptions{GOOS: "linux", OpenCodeMajor: 1, Confirm: confirm, EnvPresent: present}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", MCP: mcpOpts, URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", MCP: mcpOpts, URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, MCP: mcpOpts, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	type wantWarn struct {
		code   string
		params map[string]string
	}
	wants := []wantWarn{
		{ops.WMCPVarMissing, map[string]string{"name": "srv", "var": "MISSING_VAR"}},
		{ops.WMCPOptionUnsupported, map[string]string{"name": "r1", "option": "oauth.authServerMetadataUrl"}},
		{ops.WMCPOptionUnsupported, map[string]string{"name": "r1", "option": "opencode.timeout"}},
	}
	for _, want := range wants {
		count := 0
		for _, w := range linked.Warnings {
			if w.Code != want.code {
				continue
			}
			match := true
			for k, v := range want.params {
				if w.Params[k] != v {
					match = false
				}
			}
			if match {
				count++
			}
		}
		if count != 1 {
			t.Errorf("warning %s %v appeared %d times, want 1: %+v", want.code, want.params, count, linked.Warnings)
		}
	}
	for _, w := range linked.Warnings {
		for _, value := range w.Params {
			if strings.Contains(value, secret) {
				t.Errorf("warning leaked value: %+v", w)
			}
		}
	}
	claudeFile, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(claudeFile), secret) {
		t.Error("claude file contains the environment value")
	}
	if !strings.Contains(string(claudeFile), `"scopes"`) {
		t.Errorf("claude oauth scope missing: %s", claudeFile)
	}
	openFile, err := os.ReadFile(filepath.Join(root, "repos", "api", "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(openFile), secret) {
		t.Error("opencode file contains the environment value")
	}
	if strings.Contains(string(openFile), "authServerMetadataUrl") {
		t.Errorf("V1 kept authServerMetadataUrl: %s", openFile)
	}
	if !strings.Contains(string(openFile), `"timeout": 2000`) && !strings.Contains(string(openFile), `"timeout":2000`) {
		t.Errorf("V1 timeout did not take catalog: %s", openFile)
	}
}

func TestMCPPushRejectsUnreviewableFiles(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	const secret = "invented-secret-value-4421"
	cases := map[string]string{
		"invalid json":       `{"format":"cherenkov-1","type":"local","command":"npx","env":{"A":"` + secret + `"`,
		"root array":         `["` + secret + `"]`,
		"unknown field":      `{"format":"cherenkov-1","type":"local","command":"npx","extra":"` + secret + `"}`,
		"wrong env type":     `{"format":"cherenkov-1","type":"local","command":"npx","env":{"A":1}}`,
		"wrong args type":    `{"format":"cherenkov-1","type":"local","command":"npx","args":"` + secret + `"}`,
		"override key":       `{"format":"cherenkov-1","type":"local","command":"npx","claude":{"command":"` + secret + `"}}`,
		"oauth unknown":      `{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientSecret":"` + secret + `"}}`,
		"oauth wrong type":   `{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"callbackPort":"` + secret + `"}}`,
		"opencode wrong key": `{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"url":"` + secret + `"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			writeMCP(t, root, "db", body)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeFormatInvalid) {
				t.Fatalf("PushLoom error = %v, want E_FORMAT_INVALID", err)
			}
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatalf("error = %T", err)
			}
			if !strings.Contains(ferr.Params["file"], "loom/knowledge/main/mcp/db.json") {
				t.Errorf("file param = %q", ferr.Params["file"])
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) {
					t.Errorf("error leaked value: %+v", ferr.Params)
				}
			}
			status := run(t, r, filepath.Join(root, "loom"), "status", "--porcelain", "--untracked-files=all")
			if !strings.Contains(status, "knowledge/main/mcp/db.json") {
				t.Errorf("file was staged or committed: %q", status)
			}
			if _, statErr := os.Stat(filepath.Join(root, "loom", ".git", "refs", "heads", "main")); statErr == nil {
				t.Error("a commit was created")
			}
		})
	}
}

func TestMCPPushDetectsExpandedSecrets(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	const secret = "invented-secret-value-9917"
	cases := map[string]string{
		"env literal":      `{"format":"cherenkov-1","type":"local","command":"npx","env":{"A":"` + secret + `"}}`,
		"header bearer":    `{"format":"cherenkov-1","type":"remote","url":"https://x","headers":{"Authorization":"Bearer ` + secret + `"}}`,
		"url query":        `{"format":"cherenkov-1","type":"remote","url":"https://x/mcp?token=` + secret + `"}`,
		"url fragment":     `{"format":"cherenkov-1","type":"remote","url":"https://x/mcp#access_token=` + secret + `"}`,
		"url password":     `{"format":"cherenkov-1","type":"remote","url":"https://user:` + secret + `@x/mcp"}`,
		"arg equals":       `{"format":"cherenkov-1","type":"local","command":"npx","args":["--token=` + secret + `"]}`,
		"arg space":        `{"format":"cherenkov-1","type":"local","command":"npx","args":["--password","` + secret + `"]}`,
		"arg env style":    `{"format":"cherenkov-1","type":"local","command":"npx","args":["API_KEY=` + secret + `"]}`,
		"arg header":       `{"format":"cherenkov-1","type":"local","command":"npx","args":["--header","Authorization: ` + secret + `"]}`,
		"arg bearer":       `{"format":"cherenkov-1","type":"local","command":"npx","args":["Bearer ` + secret + `"]}`,
		"arg url query":    `{"format":"cherenkov-1","type":"local","command":"npx","args":["https://x/mcp?api_key=` + secret + `"]}`,
		"arg url password": `{"format":"cherenkov-1","type":"local","command":"npx","args":["https://user:` + secret + `@x/mcp"]}`,
		"override oauth":   `{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"` + secret + `"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			writeMCP(t, root, "db", body)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeLoomSecretSuspect) {
				t.Fatalf("PushLoom error = %v, want E_LOOM_SECRET_SUSPECT", err)
			}
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal(err)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) {
					t.Errorf("error leaked value: %+v", ferr.Params)
				}
			}
			status := run(t, r, filepath.Join(root, "loom"), "status", "--porcelain", "--untracked-files=all")
			if !strings.Contains(status, "knowledge/main/mcp/db.json") {
				t.Errorf("file was staged or committed: %q", status)
			}
		})
	}
}

func TestMCPPushAcceptsNonSecrets(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "ok", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--token-file", "x", "--auth", "none", "--port", "3"],
  "env": {"A": "${A}"}
}`)
	writeMCP(t, root, "remote", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/mcp?page=2",
  "headers": {"Authorization": "Bearer ${TOKEN}"}
}`)
	result, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if !result.Committed {
		t.Error("nothing was committed")
	}
}

func TestMigrateMCPArgsRefWarns(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := cleanProject(t, r)
	const argSecret = "invented-arg-value-5521"
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/bad.json",
		`{"format":2,"type":"local","command":"npx","args":["--x=${bad-default:-`+argSecret+`}"]}`)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	for _, dry := range []bool{true, false} {
		result, err := migrateProject(t, r, ops.MigrateOptions{Root: root, DryRun: dry})
		if err != nil {
			t.Fatalf("MigrateProject dry=%v: %v", dry, err)
		}
		found := false
		for _, w := range result.Warnings {
			if w.Code == ops.WMCPArgsRef {
				found = true
				if w.Params["name"] != "bad" {
					t.Errorf("name = %q", w.Params["name"])
				}
				if !strings.Contains(w.Params["path"], "knowledge/main/mcp/bad.json") {
					t.Errorf("path = %q", w.Params["path"])
				}
				for _, value := range w.Params {
					if strings.Contains(value, argSecret) {
						t.Errorf("warning leaked arg value: %+v", w.Params)
					}
				}
			}
		}
		if !found {
			t.Errorf("dry=%v warnings = %+v, want W_MCP_ARGS_REF", dry, result.Warnings)
		}
	}
}
