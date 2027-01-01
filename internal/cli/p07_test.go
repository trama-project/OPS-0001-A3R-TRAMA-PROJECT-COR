package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
)

const damagedMCPSecret = "super-secret-content-must-not-appear"

func writeDamagedMCPs(t *testing.T, root string) []string {
	t.Helper()
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/broken-main.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp","env":{"TOKEN":"`+damagedMCPSecret+`"`)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/broken-layer.json",
		`not json `+damagedMCPSecret)
	return []string{
		"loom/knowledge/main/mcp/broken-main.json",
		"loom/knowledge/backend/mcp/broken-layer.json",
	}
}

func TestDamagedMCPWarnsWithPathAndCommandsContinue(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	if stdout, stderr, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}
	paths := writeDamagedMCPs(t, root)

	checkOutput := func(name, output string) {
		t.Helper()
		for _, path := range paths {
			if !strings.Contains(output, path) {
				t.Errorf("%s output does not name %s: %q", name, path, output)
			}
		}
		if strings.Contains(output, damagedMCPSecret) {
			t.Errorf("%s output leaked the file content: %q", name, output)
		}
	}

	stdout, stderr, code := run("project", ":link")
	if code != 0 {
		t.Fatalf("project :link = %q/%q/%d, want success", stdout, stderr, code)
	}
	checkOutput("project :link", stderr)
	for _, path := range paths {
		if got := strings.Count(stderr, path); got != 1 {
			t.Errorf("project :link warned %s %d times, want 1: %q", path, got, stderr)
		}
	}

	stdout, stderr, code = run("project", ":doctor")
	if code != 0 {
		t.Fatalf("project :doctor = %q/%q/%d, want success", stdout, stderr, code)
	}
	checkOutput("project :doctor", stdout+stderr)

	stdout, stderr, code = run("mcp", ":list")
	if code != 0 {
		t.Fatalf("mcp :list = %q/%q/%d, want success", stdout, stderr, code)
	}
	checkOutput("mcp :list", stderr+stdout)
}

func TestLoomPullWarnsOnDamagedMCP(t *testing.T) {
	skipShort(t)
	r, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	if stdout, stderr, code := run("loom", ":push"); code != 0 {
		t.Fatalf("loom :push baseline = %q/%q/%d", stdout, stderr, code)
	}
	if stdout, stderr, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}

	loom := filepath.Join(root, "loom")
	origin := runGit(t, r, loom, "remote", "get-url", "origin")
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, r, "", "clone", origin, other)
	writeCLIFile(t, other, "knowledge/backend/knowledge.json",
		`{"format":"cherenkov-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
	paths := []string{
		"loom/knowledge/main/mcp/broken-main.json",
		"loom/knowledge/backend/mcp/broken-layer.json",
	}
	writeCLIFile(t, other, "knowledge/main/mcp/broken-main.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp","env":{"TOKEN":"`+damagedMCPSecret+`"`)
	writeCLIFile(t, other, "knowledge/backend/mcp/broken-layer.json",
		`not json `+damagedMCPSecret)
	runGit(t, r, other, "add", "-A")
	runGit(t, r, other, "commit", "-m", "add damaged mcp")
	runGit(t, r, other, "push", "origin", "main")

	stdout, stderr, code := run("loom", ":pull")
	if code != 0 {
		t.Fatalf("loom :pull = %q/%q/%d, want success", stdout, stderr, code)
	}
	for _, path := range paths {
		if !strings.Contains(stderr, path) {
			t.Errorf("loom :pull output does not name %s: %q", path, stderr)
		}
	}
	if strings.Contains(stdout+stderr, damagedMCPSecret) {
		t.Errorf("loom :pull leaked the file content: %q/%q", stdout, stderr)
	}
}

func TestLoomPushRefusesDamagedMCP(t *testing.T) {
	skipShort(t)
	r, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	if stdout, stderr, code := run("loom", ":push"); code != 0 {
		t.Fatalf("loom :push baseline = %q/%q/%d", stdout, stderr, code)
	}
	loom := filepath.Join(root, "loom")
	head := runGit(t, r, loom, "rev-parse", "HEAD")
	writeCLIFile(t, loom, "knowledge/main/mcp/broken.json", `{"format":"cherenkov-1","type":"remote"`)

	stdout, stderr, code := run("loom", ":push")
	rel := "loom/knowledge/main/mcp/broken.json"
	if code != 1 {
		t.Fatalf("loom :push damaged MCP = %q/%q/%d, want exit 1", stdout, stderr, code)
	}
	if !strings.Contains(stderr, rel) {
		t.Errorf("loom :push error does not name %s: %q", rel, stderr)
	}
	if got := runGit(t, r, loom, "rev-parse", "HEAD"); got != head {
		t.Errorf("loom :push created a commit: HEAD %s, want %s", got, head)
	}
	if status := runGit(t, r, loom, "status", "--porcelain"); !strings.Contains(status, "knowledge/main/mcp/broken.json") {
		t.Errorf("the damaged file was committed: status %q", status)
	}

	// A newer canonical format still stops every command.
	writeCLIFile(t, loom, "knowledge/main/mcp/broken.json",
		`{"format":"cherenkov-2","type":"remote","url":"https://example.com/mcp"}`)
	stdout, stderr, code = run("--json", "loom", ":push")
	if code != 1 || !strings.Contains(stdout, "E_FORMAT_NEWER") || stderr != "" {
		t.Errorf("loom :push newer MCP = %q/%q/%d, want E_FORMAT_NEWER", stdout, stderr, code)
	}
}

func TestLinkStopsOnNewerMCP(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/future.json",
		`{"format":"cherenkov-2","type":"remote","url":"https://example.com/mcp"}`)
	stdout, stderr, code := run("--json", "project", ":link")
	if code != 1 || !strings.Contains(stdout, "E_FORMAT_NEWER") || !strings.Contains(stdout, "future.json") || stderr != "" {
		t.Errorf("project :link newer MCP = %q/%q/%d, want E_FORMAT_NEWER naming the file", stdout, stderr, code)
	}
}

func TestPushWarningsNameRepoInTextAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	p := ui.New(&stdout, &stderr, false, false)
	warnings := []ops.Warning{
		{Code: guard.WarningPushFailed, Params: map[string]string{"repo": "beta"}},
		{Code: guard.WarningPushSkipped, Reason: guard.ReasonNoUpstream, Params: map[string]string{"repo": "gamma"}},
	}
	writeWarnings(p, "en", warnings)
	if !strings.Contains(stderr.String(), "beta") || !strings.Contains(stderr.String(), "gamma") {
		t.Errorf("text push warnings do not name the repositories: %q", stderr.String())
	}
	encoded := opsWarnings("en", warnings)
	if len(encoded) != 2 {
		t.Fatalf("json warnings = %+v", encoded)
	}
	if encoded[0].Code != guard.WarningPushFailed || encoded[0].Params["repo"] != "beta" || !strings.Contains(encoded[0].Message, "beta") {
		t.Errorf("failed push json warning = %+v", encoded[0])
	}
	if encoded[1].Code != guard.WarningPushSkipped || encoded[1].Params["repo"] != "gamma" || !strings.Contains(encoded[1].Message, "gamma") {
		t.Errorf("skipped push json warning = %+v", encoded[1])
	}
}
