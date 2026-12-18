package grammar

import (
	"errors"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func requireFailureParams(t *testing.T, err error, code, key string, params map[string]string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
	for name, want := range params {
		if got := ferr.Params[name]; got != want {
			t.Errorf("param %s = %q, want %q", name, got, want)
		}
	}
}

func TestHelpAliasesInAllPositions(t *testing.T) {
	aliases := []string{"--help", "-help", "--h", "--?", "-h", "-?", "/h", "/?"}
	for _, alias := range aliases {
		inv, err := Parse([]string{alias})
		if err != nil || !inv.Global.Help || inv.Subject != "" || len(inv.Actions) != 0 {
			t.Errorf("global %q = %+v, %v", alias, inv, err)
		}

		inv, err = Parse([]string{"project", alias})
		if err != nil || !inv.Global.Help || inv.Subject != "project" || len(inv.Actions) != 0 {
			t.Errorf("subject %q = %+v, %v", alias, inv, err)
		}

		inv, err = Parse([]string{"project", ":join", alias})
		if err != nil || !inv.Global.Help || len(inv.Actions) != 1 || inv.Actions[0].Name != "join" {
			t.Errorf("action %q = %+v, %v", alias, inv, err)
		}
	}
}

func TestNoOtherShortFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-v"},
		{"/version"},
		{"project", ":link", "-m", "abort"},
		{"project", ":join", "-d", "."},
	} {
		_, err := Parse(args)
		if failure.Is(err, failure.CodeCLIUnknownFlag) {
			continue
		}
		t.Errorf("%v = %v, want E_CLI_UNKNOWN_FLAG", args, err)
	}
}

func TestHelpErrorsAnnexB(t *testing.T) {
	cases := []struct {
		args   []string
		code   string
		key    string
		params map[string]string
	}{
		{[]string{"repo", ":add", "--help", "url"}, failure.CodeCLIHelpTrailing, "error.cli.help_trailing",
			map[string]string{"suggestion": "trama repo :add --help"}},
		{[]string{"project", "--help", ":join"}, failure.CodeCLIHelpTrailing, "error.cli.help_trailing",
			map[string]string{"suggestion": "trama project :join --help"}},
		{[]string{"--help", "project"}, failure.CodeCLIHelpTrailing, "error.cli.help_trailing",
			map[string]string{"suggestion": "trama project --help"}},
		{[]string{"-h", "--json"}, failure.CodeCLIHelpTrailing, "error.cli.help_trailing", nil},
		{[]string{"project", ":join", "--hlep"}, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": "--hlep", "suggestion": "--help"}},
		{[]string{"project", ":join", "/help"}, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": "/help", "suggestion": "--help"}},
		{[]string{"project", ":join", "/hlp"}, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": "/hlp", "suggestion": "--help"}},
		{[]string{"project", ":join", "-H"}, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": "-H", "suggestion": "--help"}},
		{[]string{"proyecto", "--help"}, failure.CodeCLIUnknownSubject, "error.cli.unknown_subject_suggestion",
			map[string]string{"subject": "proyecto", "suggestion": "project"}},
		{[]string{"project", ":jion", "--help"}, failure.CodeCLIUnknownAction, "error.cli.unknown_action_suggestion",
			map[string]string{"action": ":jion", "suggestion": ":join"}},
	}
	for _, tc := range cases {
		_, err := Parse(tc.args)
		requireFailureParams(t, err, tc.code, tc.key, tc.params)
	}

	inv, err := Parse([]string{"repo", ":add", "--name", "x", "--help"})
	if err != nil || !inv.Global.Help || inv.Subject != "repo" || len(inv.Actions) != 1 ||
		inv.Actions[0].Name != "add" || inv.Actions[0].Modifiers["name"] != "x" {
		t.Errorf("help after modifiers = %+v, %v", inv, err)
	}

	inv, err = Parse([]string{"--lang", "es", "project", ":join", "/?"})
	if err != nil || !inv.Global.Help || inv.Global.Lang != "es" || inv.Subject != "project" ||
		len(inv.Actions) != 1 || inv.Actions[0].Name != "join" {
		t.Errorf("localized alias = %+v, %v", inv, err)
	}

	inv, err = Parse([]string{"--json", "-h"})
	if err != nil || !inv.Global.Help || !inv.Global.JSON {
		t.Errorf("--json -h = %+v, %v", inv, err)
	}
}

func TestHelpIntentOnlyForCloseSlashTokens(t *testing.T) {
	for _, token := range []string{"/home/x", "/ayuda", "/tmp"} {
		inv, err := Parse([]string{"project", ":join", token})
		if err != nil || len(inv.Actions) != 1 || inv.Actions[0].Arg == nil || *inv.Actions[0].Arg != token {
			t.Errorf("project :join %q = %+v, %v; want it parsed as the argument", token, inv, err)
		}
	}
	for _, token := range []string{"/help", "/hlp"} {
		_, err := Parse([]string{"project", ":join", token})
		requireFailureParams(t, err, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": token, "suggestion": "--help"})
		_, err = Parse([]string{token})
		requireFailureParams(t, err, failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
			map[string]string{"flag": token, "suggestion": "--help"})
	}
}

func TestEveryActionAndModifierHasValueKind(t *testing.T) {
	valid := map[ValueKind]bool{}
	for _, kind := range Kinds {
		valid[kind] = true
	}
	for subject, actions := range Commands {
		for action, spec := range actions {
			name := subject + " :" + action
			switch spec.Arg {
			case ArgNone, ArgOptional, ArgRequired:
			default:
				t.Errorf("%s has unknown Arg mode %d", name, spec.Arg)
			}
			if spec.Arg == ArgNone {
				if spec.ArgKind != "" {
					t.Errorf("%s takes no argument but has ArgKind %q", name, spec.ArgKind)
				}
			} else if !valid[spec.ArgKind] {
				t.Errorf("%s has invalid ArgKind %q", name, spec.ArgKind)
			}
			for modName, mod := range spec.Modifiers {
				if mod.Bool || len(mod.Values) > 0 {
					if mod.Kind != "" {
						t.Errorf("%s --%s is enumerated and must not set Kind", name, modName)
					}
					continue
				}
				if !valid[mod.Kind] {
					t.Errorf("%s --%s has invalid Kind %q", name, modName, mod.Kind)
				}
			}
		}
	}
}

func TestOrderTablesMatchGrammar(t *testing.T) {
	if len(SubjectOrder) != len(Commands) {
		t.Errorf("SubjectOrder has %d subjects, Commands has %d", len(SubjectOrder), len(Commands))
	}
	seenSubjects := map[string]bool{}
	for _, subject := range SubjectOrder {
		if seenSubjects[subject] {
			t.Errorf("duplicate subject %q in SubjectOrder", subject)
		}
		seenSubjects[subject] = true
		if _, ok := Commands[subject]; !ok {
			t.Errorf("SubjectOrder lists unknown subject %q", subject)
		}
	}
	for subject, actions := range Commands {
		if !seenSubjects[subject] {
			t.Errorf("subject %q is missing from SubjectOrder", subject)
		}
		order := ActionOrder[subject]
		if len(order) != len(actions) {
			t.Errorf("ActionOrder[%s] has %d actions, Commands has %d", subject, len(order), len(actions))
		}
		seenActions := map[string]bool{}
		for _, action := range order {
			if seenActions[action] {
				t.Errorf("duplicate action %s :%s in ActionOrder", subject, action)
			}
			seenActions[action] = true
			if _, ok := actions[action]; !ok {
				t.Errorf("ActionOrder lists unknown action %s :%s", subject, action)
			}
		}
		for action, spec := range actions {
			if !seenActions[action] {
				t.Errorf("action %s :%s is missing from ActionOrder", subject, action)
			}
			key := subject + "." + action
			order := ModifierOrder[key]
			if len(order) != len(spec.Modifiers) {
				t.Errorf("ModifierOrder[%s] has %d entries, action has %d", key, len(order), len(spec.Modifiers))
			}
			seenMods := map[string]bool{}
			for _, mod := range order {
				if seenMods[mod] {
					t.Errorf("duplicate modifier --%s in ModifierOrder[%s]", mod, key)
				}
				seenMods[mod] = true
				if _, ok := spec.Modifiers[mod]; !ok {
					t.Errorf("ModifierOrder[%s] lists unknown modifier --%s", key, mod)
				}
			}
			for mod := range spec.Modifiers {
				if !seenMods[mod] {
					t.Errorf("modifier --%s of %s is missing from ModifierOrder", mod, key)
				}
			}
		}
	}
}
