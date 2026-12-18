package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func TestSkillSegregateJSONAndDryRun(t *testing.T) {
	root, run := newJSONListProject(t)

	// Only main exists: no change, but arrays are never null.
	stdout, stderr, code := run("--json", "skill", ":segregate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("segregate only main = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		`"knowledge":"main"`, `"skills":["*"]`, `"changed":false`, `"removedByRepo":[]`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %s:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "null") {
		t.Errorf("output has null:\n%s", stdout)
	}

	if stdout, stderr, code := run("knowledge", ":new", "backend"); code != 0 {
		t.Fatalf("knowledge :new = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("--json", "skill", ":segregate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("segregate dry-run = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{
		`"knowledge":"main"`, `"skills":[]`, `"changed":true`, `"removedByRepo":[]`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %s:\n%s", want, stdout)
		}
	}
	var main format.Knowledge
	mainPath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	if err := store.ReadJSON(mainPath, &main); err != nil {
		t.Fatal(err)
	}
	if len(main.Skills) != 1 || main.Skills[0] != "*" {
		t.Errorf("dry-run changed main to %v", main.Skills)
	}

	stdout, stderr, code = run("skill", ":segregate")
	if code != 0 || stderr != "" {
		t.Fatalf("segregate = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "main skills:") {
		t.Errorf("text output does not show the new main list:\n%s", stdout)
	}
	if err := store.ReadJSON(mainPath, &main); err != nil {
		t.Fatal(err)
	}
	if main.Skills == nil || len(main.Skills) != 0 {
		t.Errorf("main skills = %#v, want empty", main.Skills)
	}
}

func TestSkillSegregateHelp(t *testing.T) {
	env := envFrom(map[string]string{})
	var stdout, stderr bytes.Buffer
	code := Run([]string{"skill", ":segregate", "--help"}, env, &stdout, &stderr)
	if code != 0 || stderr.String() != "" {
		t.Fatalf("help = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	if !strings.Contains(stdout.String(), "skill :segregate") || !strings.Contains(stdout.String(), "--dry-run") {
		t.Errorf("help output lacks usage or modifier:\n%s", stdout.String())
	}
}
