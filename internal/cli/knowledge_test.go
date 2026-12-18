package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnowledgeCommandsEndToEnd(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))

	stdout, stderr, code := run("knowledge", ":new", "backend")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "backend") {
		t.Fatalf("knowledge :new = %q/%q/%d", stdout, stderr, code)
	}
	for _, rel := range []string{
		"loom/knowledge/backend/knowledge.json",
		"loom/knowledge/backend/commands/.gitkeep",
		"loom/knowledge/backend/adapters/claude/.gitkeep",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	stdout, stderr, code = run("knowledge", ":assign", "--to", "backend", "api")
	if code != 0 || !strings.Contains(stderr, "trama skill :segregate --dry-run") {
		t.Fatalf("knowledge :assign = %q/%q/%d", stdout, stderr, code)
	}
	if stdout, stderr, code := run("project", ":link"); code != 0 || stderr != "" {
		t.Fatalf("project :link = %q/%q/%d", stdout, stderr, code)
	}
	if stdout, stderr, code := run("knowledge", ":list"); code != 0 || stderr != "" {
		t.Fatalf("knowledge :list = %q/%q/%d", stdout, stderr, code)
	} else if !strings.Contains(stdout, "backend") || !strings.Contains(stdout, "api") {
		t.Errorf("knowledge :list = %q", stdout)
	}

	if stdout, stderr, code := run("knowledge", ":assign", "--to", "main", "api"); code != 0 || stderr != "" {
		t.Fatalf("knowledge :assign main = %q/%q/%d", stdout, stderr, code)
	}

	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("y\n")
	t.Cleanup(func() {
		stdinIsTerminal = terminalStdin
		stdinReader = os.Stdin
	})
	if stdout, stderr, code := run("knowledge", ":remove", "backend"); code != 0 || !strings.Contains(stdout, "backend") || stderr == "" {
		t.Fatalf("knowledge :remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend")); !os.IsNotExist(err) {
		t.Error("the layer was not removed")
	}
}

func TestKnowledgeRejectsReservedAndUnsafeNames(t *testing.T) {
	skipShort(t)
	_, _, run := newCLIMCPProject(t, knowledgeTestEnv(t))

	stdout, _, code := run("--json", "knowledge", ":new", "main")
	if code != 1 || !strings.Contains(stdout, "E_KNOWLEDGE_RESERVED") {
		t.Errorf("knowledge :new main = %q/%d, want E_KNOWLEDGE_RESERVED", stdout, code)
	}
	stdout, _, code = run("--json", "knowledge", ":new", "../x")
	if code != 2 || !strings.Contains(stdout, "E_CLI_INVALID_VALUE") {
		t.Errorf("knowledge :new ../x = %q/%d, want E_CLI_INVALID_VALUE", stdout, code)
	}
}

func TestKnowledgeCommandsRefreshProjectIndex(t *testing.T) {
	skipShort(t)
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	if stdout, stderr, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}
	indexPath := filepath.Join(root, ".trama", "knowledge-index.md")
	if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
		t.Fatal("the index exists with only main")
	}

	if stdout, stderr, code := run("knowledge", ":new", "backend"); code != 0 || stderr != "" {
		t.Fatalf("knowledge :new = %q/%q/%d", stdout, stderr, code)
	}
	index := string(mustReadFile(t, indexPath))
	if !strings.Contains(index, "backend") {
		t.Fatalf("the index does not list the new layer:\n%s", index)
	}

	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("y\n")
	t.Cleanup(func() {
		stdinIsTerminal = terminalStdin
		stdinReader = os.Stdin
	})
	if stdout, stderr, code := run("knowledge", ":remove", "backend"); code != 0 {
		t.Fatalf("knowledge :remove = %q/%q/%d", stdout, stderr, code)
	}
	if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
		t.Error("the index still exists after removing the only extra layer")
	}
	if guide := string(mustReadFile(t, filepath.Join(root, "CLAUDE.md"))); strings.Contains(guide, "knowledge-index") {
		t.Errorf("CLAUDE.md still references the index:\n%s", guide)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

// knowledgeTestEnv isolates the git identity (through a temporary HOME with a
// .gitconfig) and the config folders, like TestMCPJSONListAndToggle does in
// mcp_test.go, so the tests do not depend on the machine's global git config.
func knowledgeTestEnv(t *testing.T) func(string) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"),
		[]byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cfg := t.TempDir()
	return envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
}
