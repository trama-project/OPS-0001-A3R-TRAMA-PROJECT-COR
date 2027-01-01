package grammar

import (
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestPln0036ShowGrammarModifiers(t *testing.T) {
	inv, err := Parse([]string{"mcp", ":show"})
	if err != nil {
		t.Fatalf("mcp :show without name: %v", err)
	}
	action := inv.Actions[0]
	if action.Arg != nil {
		t.Errorf("arg = %v, want nil", *action.Arg)
	}
	if action.Mod("main") != "false" || action.Mod("hide") != "true" || action.Mod("reveal") != "false" {
		t.Errorf("boolean defaults = main %q hide %q reveal %q", action.Mod("main"), action.Mod("hide"), action.Mod("reveal"))
	}
	if _, present := action.Modifiers["knowledge"]; present {
		t.Error("knowledge should have no implicit value")
	}
	if action.Mod("knowledge") != "" {
		t.Errorf("knowledge default = %q, want empty", action.Mod("knowledge"))
	}

	inv, err = Parse([]string{"mcp", ":show", "--knowledge", "backend", "--reveal", "db"})
	if err != nil {
		t.Fatalf("mcp :show modifiers: %v", err)
	}
	action = inv.Actions[0]
	if action.Arg == nil || *action.Arg != "db" {
		t.Errorf("arg = %v", action.Arg)
	}
	if action.Mod("knowledge") != "backend" || action.Mod("reveal") != "true" || action.Mod("main") != "false" {
		t.Errorf("modifiers = %+v", action.Modifiers)
	}

	for _, args := range [][]string{
		{"mcp", ":show", "--main", "db"},
		{"mcp", ":show", "--hide=false", "db"},
		{"mcp", ":show", "--main=true", "--hide=false"},
	} {
		if _, err := Parse(args); err != nil {
			t.Errorf("Parse(%v) = %v", args, err)
		}
	}

	conflicts := []struct {
		args  []string
		first string
		last  string
	}{
		{[]string{"mcp", ":show", "--main", "--knowledge", "main"}, "--main", "--knowledge"},
		{[]string{"mcp", ":show", "--knowledge", "backend", "--main"}, "--main", "--knowledge"},
		{[]string{"mcp", ":show", "--hide", "--reveal"}, "--hide", "--reveal"},
		{[]string{"mcp", ":show", "--reveal", "--hide=true", "db"}, "--hide", "--reveal"},
		{[]string{"mcp", ":show", "--main", "--knowledge", "main", "--reveal"}, "--main", "--knowledge"},
	}
	for _, tc := range conflicts {
		_, err := Parse(tc.args)
		if !failure.Is(err, failure.CodeCLIFlagConflict) {
			t.Errorf("Parse(%v) = %v, want E_CLI_FLAG_CONFLICT", tc.args, err)
			continue
		}
		ferr := err.(*failure.Error)
		if ferr.Key != "error.cli.flag_conflict_pair" || ferr.Params["first"] != tc.first || ferr.Params["second"] != tc.last {
			t.Errorf("Parse(%v) error = %s %s %+v", tc.args, ferr.Key, ferr.Code, ferr.Params)
		}
	}

	// A boolean with =false does not count.
	for _, args := range [][]string{
		{"mcp", ":show", "--main=false", "--knowledge", "backend"},
		{"mcp", ":show", "--hide=false", "--reveal"},
		{"mcp", ":show", "--hide", "--reveal=false"},
	} {
		if _, err := Parse(args); err != nil {
			t.Errorf("Parse(%v) = %v, want no conflict", args, err)
		}
	}
}
