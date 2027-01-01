package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// newJSONListProject creates an isolated project with an uncommitted-empty
// state (no repos, skills, imports or MCP) and a local bare loom remote.
func newJSONListProject(t *testing.T) (string, func(...string) (string, string, int)) {
	t.Helper()
	env := knowledgeTestEnv(t)
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	loomBare := filepath.Join(t.TempDir(), "loom.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", loomBare)
	work := t.TempDir()
	t.Chdir(work)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("project", ":new", "--loom-remote", fileURLOf(loomBare), "demo")
	if code != 0 {
		t.Fatalf("project :new = %q/%q/%d", stdout, stderr, code)
	}
	root := filepath.Join(work, "demo")
	t.Chdir(root)
	loom := filepath.Join(root, "loom")
	runGit(t, r, loom, "add", "-A")
	runGit(t, r, loom, "-c", "user.name=Trama E2E", "-c", "user.email=trama@example.com", "commit", "-m", "init")
	runGit(t, r, loom, "push", "-u", "origin", "main")
	return root, run
}

func clearMainAgents(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var k format.Knowledge
	if err := store.ReadJSON(path, &k); err != nil {
		t.Fatal(err)
	}
	k.Agents = []string{}
	if err := store.WriteJSON(path, k); err != nil {
		t.Fatal(err)
	}
}

func rawObject(t *testing.T, raw string) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	return obj
}

func TestJSONEmptyDataLists(t *testing.T) {
	root, run := newJSONListProject(t)
	clearMainAgents(t, root)

	commands := [][]string{
		{"--json", "repo", ":list"},
		{"--json", "repo", ":fetch"},
		{"--json", "agent", ":list"},
		{"--json", "skill", ":list"},
		{"--json", "knowledge", ":imports"},
		{"--json", "mcp", ":list"},
	}
	for _, args := range commands {
		name := strings.Join(args, " ")
		t.Run(name, func(t *testing.T) {
			stdout, stderr, code := run(args...)
			if code != 0 || stderr != "" {
				t.Fatalf("%s = %q/%q/%d", name, stdout, stderr, code)
			}
			if !strings.Contains(stdout, `"data":[]`) {
				t.Errorf("%s raw JSON has no empty data array:\n%s", name, stdout)
			}
			if strings.Contains(stdout, `"data":null`) {
				t.Errorf("%s raw JSON has data null:\n%s", name, stdout)
			}
			if !strings.Contains(stdout, `"warnings":[]`) {
				t.Errorf("%s raw JSON has no empty warnings array:\n%s", name, stdout)
			}
		})
	}
}

func TestJSONWarningsAlwaysArrayAndErrorsWithoutData(t *testing.T) {
	_, run := newJSONListProject(t)

	stdout, stderr, code := run("--json", "repo", ":list")
	if code != 0 || stderr != "" {
		t.Fatalf("success = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"warnings":[]`) {
		t.Errorf("success has no empty warnings array:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "repo", ":remove", "ghost")
	if code != 1 || stderr != "" {
		t.Fatalf("execution error = %q/%q/%d, want code 1", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"warnings":[]`) {
		t.Errorf("execution error has no empty warnings array:\n%s", stdout)
	}
	if obj := rawObject(t, stdout); func() bool { _, ok := obj["data"]; return ok }() {
		t.Errorf("execution error has a data key:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "repo", ":bogus")
	if code != 2 || stderr != "" {
		t.Fatalf("usage error = %q/%q/%d, want code 2", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"warnings":[]`) {
		t.Errorf("usage error has no empty warnings array:\n%s", stdout)
	}
	if obj := rawObject(t, stdout); func() bool { _, ok := obj["data"]; return ok }() {
		t.Errorf("usage error has a data key:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "--help")
	if code != 2 || stderr != "" {
		t.Fatalf("flag conflict = %q/%q/%d, want code 2", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"warnings":[]`) {
		t.Errorf("flag conflict has no empty warnings array:\n%s", stdout)
	}
	if obj := rawObject(t, stdout); func() bool { _, ok := obj["data"]; return ok }() {
		t.Errorf("flag conflict has a data key:\n%s", stdout)
	}
}

func TestJSONNonNilSliceHelper(t *testing.T) {
	cases := []struct {
		name string
		data any
	}{
		{"builtins", nonNilSlice([]builtinData(nil))},
		{"knowledge list", nonNilSlice([]knowledgeInfoData(nil))},
		{"strings", nonNilSlice([]string(nil))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != "[]" {
				t.Errorf("json = %s, want []", raw)
			}
		})
	}

	raw, err := json.Marshal(knowledgeRemoveData{Knowledge: "backend", Files: nonNilSlice([]string(nil))})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"files":[]`) {
		t.Errorf("knowledgeRemoveData files = %s, want files []", raw)
	}
}

func TestJSONNestedEmptyLists(t *testing.T) {
	root, run := newJSONListProject(t)
	requireOK := func(name string, stdout, stderr string, code int) {
		t.Helper()
		if code != 0 || stderr != "" {
			t.Fatalf("%s = %q/%q/%d", name, stdout, stderr, code)
		}
	}

	stdout, stderr, code := run("--json", "project", ":status")
	requireOK("project :status", stdout, stderr, code)
	for _, field := range []string{`"repos":[]`, `"agents":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("project :status lacks %s:\n%s", field, stdout)
		}
	}

	stdout, stderr, code = run("--json", "repo", ":check")
	requireOK("repo :check", stdout, stderr, code)
	if !strings.Contains(stdout, `"repos":[]`) {
		t.Errorf("repo :check lacks repos []:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "project", ":migrate", "--dry-run")
	requireOK("project :migrate", stdout, stderr, code)
	if !strings.Contains(stdout, `"files":[]`) {
		t.Errorf("project :migrate lacks files []:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "project", ":doctor")
	requireOK("project :doctor", stdout, stderr, code)
	obj := rawObject(t, stdout)
	data, _ := obj["data"].(map[string]any)
	for _, field := range []string{"versions", "builtins", "findings"} {
		value, ok := data[field]
		if !ok {
			t.Errorf("project :doctor lacks %s:\n%s", field, stdout)
			continue
		}
		if _, ok := value.([]any); !ok {
			t.Errorf("project :doctor %s = %T, want array:\n%s", field, value, stdout)
		}
	}

	stdout, stderr, code = run("--json", "knowledge", ":new", "backend")
	requireOK("knowledge :new", stdout, stderr, code)
	for _, field := range []string{`"repos":[]`, `"skills":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("knowledge :new lacks %s:\n%s", field, stdout)
		}
	}

	stdout, stderr, code = run("--json", "knowledge", ":list")
	requireOK("knowledge :list", stdout, stderr, code)
	for _, field := range []string{`"repos":[]`, `"skills":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("knowledge :list lacks %s:\n%s", field, stdout)
		}
	}

	// Dry-run import of an empty folder produces empty nested lists.
	emptySource := t.TempDir()
	stdout, stderr, code = run("--json", "knowledge", ":import", "--from", "path", "--dry-run", emptySource)
	requireOK("knowledge :import empty", stdout, stderr, code)
	for _, field := range []string{`"mcp":[]`, `"mcp_vars":[]`, `"cleanup":[]`, `"plan":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("knowledge :import lacks %s:\n%s", field, stdout)
		}
	}

	// A skill with no selected agents has agents [].
	skillSrc := t.TempDir()
	writeCLIFile(t, skillSrc, "SKILL.md", "---\nname: alpha\ndescription: Alpha\n---\n")
	stdout, stderr, code = run("--json", "skill", ":add", "--from", "path", skillSrc)
	requireOK("skill :add", stdout, stderr, code)
	stdout, stderr, code = run("--json", "skill", ":list")
	requireOK("skill :list", stdout, stderr, code)
	if !strings.Contains(stdout, `"agents":[]`) {
		t.Errorf("skill :list lacks agents []:\n%s", stdout)
	}

	// An MCP entry with no OS, repos, references or agents has all [].
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/remote.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	stdout, stderr, code = run("--json", "mcp", ":list")
	requireOK("mcp :list", stdout, stderr, code)
	for _, field := range []string{`"os":[]`, `"repos":[]`, `"references":[]`, `"agents":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("mcp :list lacks %s:\n%s", field, stdout)
		}
	}
}

func TestJSONLoomAndJoinNestedEmptyLists(t *testing.T) {
	root, run := newJSONListProject(t)
	r := mustRunner(t)
	requireOK := func(name string, stdout, stderr string, code int) {
		t.Helper()
		if code != 0 || stderr != "" {
			t.Fatalf("%s = %q/%q/%d", name, stdout, stderr, code)
		}
	}

	stdout, stderr, code := run("--json", "loom", ":push")
	requireOK("loom :push", stdout, stderr, code)
	if !strings.Contains(stdout, `"changes":[]`) {
		t.Errorf("loom :push lacks changes []:\n%s", stdout)
	}

	stdout, stderr, code = run("--json", "loom", ":pull")
	requireOK("loom :pull", stdout, stderr, code)
	for _, field := range []string{`"new_repos":[]`, `"removed_repos":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("loom :pull lacks %s:\n%s", field, stdout)
		}
	}

	newRemote := filepath.Join(t.TempDir(), "other.git")
	runGit(t, r, "", "init", "--bare", "-b", "main", newRemote)
	stdout, stderr, code = run("--json", "loom", ":relocate", "--dry-run", fileURLOf(newRemote))
	requireOK("loom :relocate", stdout, stderr, code)
	for _, field := range []string{`"repos":[]`, `"missing":[]`} {
		if !strings.Contains(stdout, field) {
			t.Errorf("loom :relocate lacks %s:\n%s", field, stdout)
		}
	}

	// Joining an empty-loom project produces an empty repos list.
	loomURL := runGit(t, r, filepath.Join(root, "loom"), "config", "--get", "remote.origin.url")
	t.Chdir(t.TempDir())
	stdout, stderr, code = run("--json", "project", ":join", "--dir", t.TempDir(), loomURL)
	requireOK("project :join", stdout, stderr, code)
	if !strings.Contains(stdout, `"repos":[]`) {
		t.Errorf("project :join lacks repos []:\n%s", stdout)
	}
}

func mustRunner(t *testing.T) gitx.Runner {
	t.Helper()
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	return r
}

func TestJSONImportAndSkillAddHonorLayer(t *testing.T) {
	root, run := newJSONListProject(t)
	requireOK := func(name string, stdout, stderr string, code int) {
		t.Helper()
		if code != 0 || stderr != "" {
			t.Fatalf("%s = %q/%q/%d", name, stdout, stderr, code)
		}
	}
	mainPath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var main format.Knowledge
	if err := store.ReadJSON(mainPath, &main); err != nil {
		t.Fatal(err)
	}
	main.Skills = []string{}
	if err := store.WriteJSON(mainPath, main); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run("--json", "knowledge", ":new", "backend")
	requireOK("knowledge :new", stdout, stderr, code)

	source := filepath.Join(t.TempDir(), "knowledge-core")
	writeCLIFile(t, source, "AGENTS.md", "# old shared\n")
	writeCLIFile(t, source, "commands/review.md", "---\nname: review\ndescription: Review\n---\nBody\n")
	stdout, stderr, code = run("--json", "knowledge", ":import", "--from", "path", "--into", "backend", source)
	requireOK("knowledge :import into", stdout, stderr, code)
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend", "commands", "review.md")); err != nil {
		t.Errorf("backend did not receive the imported command: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "commands", "review.md")); !os.IsNotExist(err) {
		t.Errorf("main received the imported command: %v", err)
	}

	skillSrc := t.TempDir()
	writeCLIFile(t, skillSrc, "SKILL.md", "---\nname: alpha\ndescription: Alpha\n---\n")
	stdout, stderr, code = run("--json", "skill", ":add", "--from", "path", "--knowledge", "backend", skillSrc)
	requireOK("skill :add to layer", stdout, stderr, code)
	var backend format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "backend", "knowledge.json"), &backend); err != nil {
		t.Fatal(err)
	}
	if len(backend.Skills) != 1 || backend.Skills[0] != "alpha" {
		t.Errorf("backend skills = %v, want [alpha]", backend.Skills)
	}
	if err := store.ReadJSON(mainPath, &main); err != nil {
		t.Fatal(err)
	}
	if len(main.Skills) != 0 {
		t.Errorf("main skills = %v, want empty", main.Skills)
	}

	// Without the modifier both commands keep using main.
	mainSource := filepath.Join(t.TempDir(), "knowledge-core")
	writeCLIFile(t, mainSource, "AGENTS.md", "# old shared\n")
	writeCLIFile(t, mainSource, "commands/maincmd.md", "---\nname: maincmd\ndescription: Main\n---\nBody\n")
	stdout, stderr, code = run("--json", "knowledge", ":import", "--from", "path", mainSource)
	requireOK("knowledge :import default", stdout, stderr, code)
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "commands", "maincmd.md")); err != nil {
		t.Errorf("main did not receive the default import: %v", err)
	}
	betaSrc := t.TempDir()
	writeCLIFile(t, betaSrc, "SKILL.md", "---\nname: beta\ndescription: Beta\n---\n")
	stdout, stderr, code = run("--json", "skill", ":add", "--from", "path", betaSrc)
	requireOK("skill :add default", stdout, stderr, code)
	if err := store.ReadJSON(mainPath, &main); err != nil {
		t.Fatal(err)
	}
	if len(main.Skills) != 1 || main.Skills[0] != "beta" {
		t.Errorf("main skills = %v, want [beta]", main.Skills)
	}
}
