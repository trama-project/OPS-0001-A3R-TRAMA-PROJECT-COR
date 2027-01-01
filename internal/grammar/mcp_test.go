package grammar

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestMCPAddGrammar(t *testing.T) {
	inv, err := Parse([]string{"mcp", ":add"})
	if err != nil {
		t.Fatalf("mcp :add: %v", err)
	}
	action := inv.Actions[0]
	if action.Arg != nil {
		t.Errorf("arg = %v, want nil", *action.Arg)
	}
	if action.Mod("knowledge") != "main" {
		t.Errorf("knowledge default = %q", action.Mod("knowledge"))
	}
	if action.Mod("dry-run") != "false" {
		t.Errorf("dry-run default = %q", action.Mod("dry-run"))
	}

	inv, err = Parse([]string{"mcp", ":add", "--file", "readme.md", "--name", "db", "--knowledge", "backend", "--dry-run"})
	if err != nil {
		t.Fatalf("mcp :add with modifiers: %v", err)
	}
	action = inv.Actions[0]
	if action.Modifiers["file"] != "readme.md" || action.Modifiers["name"] != "db" ||
		action.Mod("knowledge") != "backend" || action.Mod("dry-run") != "true" {
		t.Errorf("modifiers = %+v", action.Modifiers)
	}

	// The block is never an argument.
	_, err = Parse([]string{"mcp", ":add", `{"mcpServers":{}}`})
	if !failure.Is(err, failure.CodeCLITooManyArgs) {
		t.Errorf("block argument = %v, want E_CLI_TOO_MANY_ARGS", err)
	}
}

func TestMCPShowRemoveGrammar(t *testing.T) {
	inv, err := Parse([]string{"mcp", ":show", "db"})
	if err != nil {
		t.Fatalf("mcp :show: %v", err)
	}
	if inv.Actions[0].Arg == nil || *inv.Actions[0].Arg != "db" {
		t.Errorf("show arg = %v", inv.Actions[0].Arg)
	}
	inv, err = Parse([]string{"mcp", ":show"})
	if err != nil {
		t.Fatalf("show without name should be accepted: %v", err)
	}
	if inv.Actions[0].Arg != nil {
		t.Errorf("show without name arg = %v, want nil", inv.Actions[0].Arg)
	}

	inv, err = Parse([]string{"mcp", ":remove", "db"})
	if err != nil {
		t.Fatalf("mcp :remove: %v", err)
	}
	if _, present := inv.Actions[0].Modifiers["knowledge"]; present {
		t.Error("remove --knowledge should not have an implicit value")
	}
	if got := inv.Actions[0].Mod("knowledge"); got != "" {
		t.Errorf("remove knowledge default = %q, want empty", got)
	}
	inv, err = Parse([]string{"mcp", ":remove", "--knowledge", "backend", "db"})
	if err != nil {
		t.Fatalf("mcp :remove --knowledge: %v", err)
	}
	if inv.Actions[0].Mod("knowledge") != "backend" {
		t.Errorf("knowledge = %q", inv.Actions[0].Mod("knowledge"))
	}
	if _, err := Parse([]string{"mcp", ":remove"}); !failure.Is(err, failure.CodeCLIMissingArg) {
		t.Errorf("remove without arg = %v", err)
	}
}

func TestMCPAddUnknownFlagAndDuplicates(t *testing.T) {
	if _, err := Parse([]string{"mcp", ":add", "--bogus"}); !failure.Is(err, failure.CodeCLIUnknownFlag) {
		t.Errorf("unknown flag = %v", err)
	}
	if _, err := Parse([]string{"mcp", ":add", "--name", "a", "--name", "b"}); !failure.Is(err, failure.CodeCLIDuplicateFlag) {
		t.Errorf("duplicate flag = %v", err)
	}
}

func TestGrammarParamsMaskTokenShapedNames(t *testing.T) {
	token := "ghp_" + "inventedtoken112233"
	cases := []struct {
		name string
		args []string
	}{
		{"unknown subject", []string{token}},
		{"unknown action", []string{"mcp", ":" + token}},
		{"unknown flag", []string{"mcp", ":list", "--" + token}},
		{"invalid value", []string{"mcp", ":add", "--dry-run=" + token}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.args)
			if err == nil {
				t.Fatal("expected an error")
			}
			ferr, ok := err.(*failure.Error)
			if !ok {
				t.Fatalf("error = %T", err)
			}
			for key, value := range ferr.Params {
				if strings.Contains(key, token) || strings.Contains(value, token) {
					t.Errorf("error echoed token: %+v", ferr.Params)
				}
			}
		})
	}
}
