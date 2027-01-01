package complete_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/complete"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, ".trama/state.json",
		`{"format":1,"createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`)
	writeFile(t, root, "loom/loom.json", `{
  "format": 2,
  "name": "demo",
  "repos": [
    {"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"backend"},
    {"name":"bot","url":"https://github.com/x/bot","branch":"main","knowledge":"main"}
  ],
  "skills": {
    "beta": {"source":"path","path":"skills/beta"},
    "alpha": {"source":"path","path":"skills/alpha"}
  }
}`)
	writeFile(t, root, "loom/knowledge/main/knowledge.json",
		`{"format":1,"skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`)
	writeFile(t, root, "loom/knowledge/backend/knowledge.json",
		`{"format":1,"skills":[],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`)
	writeFile(t, root, "loom/knowledge/main/mcp/shared.json", `{"format":2,"type":"remote","url":"https://x/mcp"}`)
	writeFile(t, root, "loom/knowledge/backend/mcp/db.json", `{"format":2,"type":"remote","url":"https://y/mcp"}`)
	writeFile(t, root, "loom/knowledge/main/context/imported/ledger.json",
		`{"format":1,"entries":[{"path":"knowledge/main/context/imported/api/AGENTS.md"}]}`)
	return root
}

func suggestionValues(result complete.Result) []string {
	values := make([]string, 0, len(result.Suggestions))
	for _, suggestion := range result.Suggestions {
		values = append(values, suggestion.Value)
	}
	return values
}

func TestCompletionScenarios(t *testing.T) {
	root := fakeProject(t)
	loader := complete.DiskLoader(root)

	subjects := []string{"project", "loom", "repo", "agent", "skill", "knowledge", "mcp", "config", "help"}
	globalFlags := []string{"--help", "--version", "--lang", "--colorfull", "--offcolor", "--json"}
	projectActions := []string{":new", ":join", ":link", ":unlink", ":status", ":doctor", ":migrate", ":builtins"}
	repos := []string{"api", "bot"}
	skills := []string{"alpha", "beta"}
	layers := []string{"main", "backend"}
	mcp := []string{"db", "shared"}
	builtins := []string{"cmd-create-new-adr", "cmd-trama-normalize"}
	agents := []string{"claude", "opencode"}

	cases := []struct {
		name      string
		args      []string
		want      []string
		directive string
	}{
		{"1 subjects", []string{""}, subjects, ""},
		{"2 subject prefix", []string{"pr"}, []string{"project"}, ""},
		{"3 global dash", []string{"-"}, globalFlags, ""},
		{"3 global double dash", []string{"--"}, globalFlags, ""},
		{"4 global lang", []string{"--lang", ""}, []string{"en", "es"}, ""},
		{"4 config lang", []string{"config", ":lang", ""}, []string{"en", "es"}, ""},
		{"5 actions", []string{"project", ""}, projectActions, ""},
		{"5 help after subject", []string{"project", "-"}, []string{"--help"}, ""},
		{"6 action prefix", []string{"project", ":j"}, []string{":join"}, ""},
		{"7 help topics", []string{"help", ""}, []string{":layers", ":mcp", ":completion", ":modes"}, ""},
		{"8 action modifiers", []string{"project", ":join", "--"}, []string{"--from", "--dir", "--transport", "--help"}, ""},
		{"9 from value", []string{"project", ":join", "--from", ""}, []string{"loom", "repo"}, ""},
		{"9 from equals", []string{"project", ":join", "--from="}, []string{"loom", "repo"}, ""},
		{"10 used modifier", []string{"project", ":join", "--from", "loom", "--"}, []string{"--dir", "--transport", "--help"}, ""},
		{"11 boolean value", []string{"project", ":migrate", "--dry-run="}, []string{"true", "false"}, ""},
		{"11 boolean bare suggests values", []string{"project", ":migrate", "--dry-run", ""}, []string{"true", "false", "--help"}, ""},
		{"11 boolean relocate suggests values", []string{"loom", ":relocate", "--dry-run", ""}, []string{"true", "false"}, ""},
		{"11 boolean separate value is not argument", []string{"knowledge", ":import", "--dry-run", "false", ""}, repos, ""},
		{"11 boolean equals hides values", []string{"project", ":migrate", "--dry-run=true", ""}, []string{"--help"}, ""},
		{"11 boolean consumed value hides values", []string{"project", ":migrate", "--dry-run", "true", ""}, []string{"--help"}, ""},
		{"12 as value", []string{"knowledge", ":import", "--as", ""}, []string{"knowledge", "documents", "tools"}, ""},
		{"13 dir", []string{"project", ":join", "--dir", ""}, nil, complete.DirectiveDirs},
		{"14 skill path dir", []string{"skill", ":add", "--from", "path", "--path", ""}, nil, complete.DirectiveDirs},
		{"15 import path files", []string{"knowledge", ":import", "--from", "path", ""}, nil, complete.DirectiveFiles},
		{"15 import repo repos", []string{"knowledge", ":import", "--from", "repo", ""}, repos, ""},
		{"15 import default repos", []string{"knowledge", ":import", ""}, repos, ""},
		{"16 repo remove", []string{"repo", ":remove", ""}, repos, ""},
		{"17 skill enable", []string{"skill", ":enable", ""}, skills, ""},
		{"17 skill enable knowledge", []string{"skill", ":enable", "--knowledge", ""}, layers, ""},
		{"18 knowledge assign repo", []string{"knowledge", ":assign", ""}, repos, ""},
		{"18 knowledge assign to", []string{"knowledge", ":assign", "--to", ""}, layers, ""},
		{"19 mcp enable", []string{"mcp", ":enable", ""}, mcp, ""},
		{"19 mcp actions", []string{"mcp", ""}, []string{":add", ":show", ":remove", ":list", ":disable", ":enable"}, ""},
		{"19 mcp add modifiers", []string{"mcp", ":add", "--"}, []string{"--file", "--name", "--knowledge", "--dry-run", "--help"}, ""},
		{"19 mcp add knowledge", []string{"mcp", ":add", "--knowledge", ""}, layers, ""},
		{"19 mcp add file", []string{"mcp", ":add", "--file", ""}, nil, complete.DirectiveFiles},
		{"19 mcp show", []string{"mcp", ":show", ""}, mcp, ""},
		{"19 mcp remove", []string{"mcp", ":remove", ""}, mcp, ""},
		{"19 mcp remove knowledge", []string{"mcp", ":remove", "--knowledge", ""}, layers, ""},
		{"20 agent add", []string{"agent", ":add", ""}, agents, ""},
		{"20 agent mode", []string{"agent", ":add", "--mode", ""}, []string{"repo", "project"}, ""},
		{"21 builtins", []string{"project", ":builtins", "--disable", ""}, builtins, ""},
		{"22 repo url none", []string{"repo", ":add", ""}, nil, ""},
		{"22 relocate url none", []string{"loom", ":relocate", ""}, nil, ""},
		{"22 message free none", []string{"loom", ":push", "--message", ""}, nil, ""},
		{"23 after argument none", []string{"repo", ":remove", "foo", ""}, nil, ""},
		{"26 after help none", []string{"project", ":join", "--help", ""}, nil, ""},
		{"26 after alias none", []string{"project", ":join", "-h", ""}, nil, ""},
		{"26 after global help none", []string{"--help", ""}, nil, ""},
		{"settle ledger paths", []string{"knowledge", ":settle", ""}, []string{"knowledge/main/context/imported/api/AGENTS.md"}, ""},
		{"config completion shells", []string{"config", ":completion", ""}, []string{"powershell", "bash", "zsh", "fish"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := complete.Complete("en", tc.args, loader)
			directive := tc.directive
			if directive == "" {
				directive = complete.DirectiveNone
			}
			if result.Directive != directive {
				t.Errorf("directive = %q, want %q", result.Directive, directive)
			}
			if got := suggestionValues(result); !slices.Equal(got, tc.want) {
				t.Errorf("values = %v, want %v", got, tc.want)
			}
			for _, suggestion := range result.Suggestions {
				if suggestion.Description == "" {
					t.Errorf("suggestion %q has no description", suggestion.Value)
				}
			}
		})
	}
}

func TestCompletionOutsideProjectAndDamagedState(t *testing.T) {
	empty := t.TempDir()
	loader := complete.DiskLoader(empty)
	result := complete.Complete("en", []string{"repo", ":remove", ""}, loader)
	if len(result.Suggestions) != 0 || result.Directive != complete.DirectiveNone {
		t.Errorf("outside project = %+v, want no project suggestions", result)
	}
	result = complete.Complete("en", []string{"project", ""}, loader)
	if len(result.Suggestions) == 0 {
		t.Error("outside project lost the static action suggestions")
	}
	result = complete.Complete("en", []string{"project", ":join", "--dir", ""}, loader)
	if result.Directive != complete.DirectiveDirs {
		t.Errorf("outside project dir directive = %q, want :dirs", result.Directive)
	}

	damaged := fakeProject(t)
	writeFile(t, damaged, ".trama/state.json", `{"format":1, broken`)
	result = complete.Complete("en", []string{"repo", ":remove", ""}, complete.DiskLoader(damaged))
	if len(result.Suggestions) != 0 || result.Directive != complete.DirectiveNone {
		t.Errorf("damaged state = %+v, want only static", result)
	}
}

func TestCompletionSlowStateFallsBackToStatic(t *testing.T) {
	old := complete.StateTimeout
	complete.StateTimeout = 10 * time.Millisecond
	defer func() { complete.StateTimeout = old }()

	slow := func() complete.State {
		time.Sleep(150 * time.Millisecond)
		return complete.State{Repos: []string{"api"}}
	}
	result := complete.Complete("en", []string{"repo", ":remove", ""}, slow)
	if len(result.Suggestions) != 0 || result.Directive != complete.DirectiveNone {
		t.Errorf("slow state = %+v, want static only", result)
	}
	result = complete.Complete("en", []string{"project", ""}, slow)
	if len(result.Suggestions) == 0 {
		t.Error("slow state lost the static action suggestions")
	}
}

func TestCompletionUsesActiveLanguage(t *testing.T) {
	root := fakeProject(t)
	loader := complete.DiskLoader(root)
	result := complete.Complete("es", []string{"project", ""}, loader)
	if len(result.Suggestions) == 0 {
		t.Fatal("no suggestions")
	}
	if got, want := result.Suggestions[0].Description, i18n.T("es", "help.action.project.new", nil); got != want {
		t.Errorf("spanish description = %q, want %q", got, want)
	}
}
