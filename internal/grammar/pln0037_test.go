package grammar

import (
	"errors"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func TestPln0037TransportGrammar(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "project join ssh",
			args: []string{"project", ":join", "--transport", "ssh", "https://github.com/x/loom"},
			want: "ssh",
		},
		{
			name: "project join https equals",
			args: []string{"project", ":join", "--transport=https", "https://github.com/x/loom"},
			want: "https",
		},
		{
			name: "project join absent",
			args: []string{"project", ":join", "https://github.com/x/loom"},
			want: "",
		},
		{
			name: "project join with other modifiers",
			args: []string{"project", ":join", "--from", "repo", "--dir", "work", "--transport", "ssh", "https://github.com/x/api"},
			want: "ssh",
		},
		{
			name: "repo fetch ssh",
			args: []string{"repo", ":fetch", "--transport", "ssh"},
			want: "ssh",
		},
		{
			name: "repo fetch https equals",
			args: []string{"repo", ":fetch", "--transport=https"},
			want: "https",
		},
		{
			name: "repo fetch absent",
			args: []string{"repo", ":fetch"},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, err := Parse(tc.args)
			if err != nil {
				t.Fatalf("Parse(%v) = %v", tc.args, err)
			}
			if len(inv.Actions) != 1 {
				t.Fatalf("actions = %d, want 1", len(inv.Actions))
			}
			if got := inv.Actions[0].Mod("transport"); got != tc.want {
				t.Errorf("Mod(transport) = %q, want %q", got, tc.want)
			}
		})
	}

	for _, args := range [][]string{
		{"project", ":join", "--transport", "http", "https://github.com/x/loom"},
		{"project", ":join", "--transport=http", "https://github.com/x/loom"},
		{"repo", ":fetch", "--transport", "http"},
	} {
		_, err := Parse(args)
		if !failure.Is(err, failure.CodeCLIInvalidValue) {
			t.Errorf("Parse(%v) = %v, want E_CLI_INVALID_VALUE", args, err)
			continue
		}
		var ferr *failure.Error
		if !errors.As(err, &ferr) {
			t.Fatalf("error type = %T, want *failure.Error", err)
		}
		if ferr.Key != "error.cli.invalid_value" || ferr.Params["flag"] != "--transport" || ferr.Params["value"] != "http" {
			t.Errorf("Parse(%v) error = %s %s %+v", args, ferr.Key, ferr.Code, ferr.Params)
		}
	}

	for _, args := range [][]string{
		{"project", ":join", "--transport"},
		{"project", ":join", "--transport=", "https://github.com/x/loom"},
		{"repo", ":fetch", "--transport"},
	} {
		if _, err := Parse(args); !failure.Is(err, failure.CodeCLIMissingValue) {
			t.Errorf("Parse(%v) = %v, want E_CLI_MISSING_VALUE", args, err)
		}
	}
}
