package complete_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/complete"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestPln0036ShowCompletionModifiers(t *testing.T) {
	root := fakeProject(t)
	loader := complete.DiskLoader(root)

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"show modifiers", []string{"mcp", ":show", "--"}, []string{"--main", "--knowledge", "--hide", "--reveal", "--help"}},
		{"show knowledge layers", []string{"mcp", ":show", "--knowledge", ""}, []string{"main", "backend"}},
		{"show hide values", []string{"mcp", ":show", "--hide", ""}, []string{"true", "false", "db", "shared"}},
		{"show reveal values", []string{"mcp", ":show", "--reveal", ""}, []string{"true", "false", "db", "shared"}},
		{"show optional name", []string{"mcp", ":show", ""}, []string{"db", "shared"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := complete.Complete("en", tc.args, loader)
			values := make([]string, 0, len(result.Suggestions))
			for _, suggestion := range result.Suggestions {
				values = append(values, suggestion.Value)
			}
			if !slices.Equal(values, tc.want) {
				t.Errorf("values = %v, want %v", values, tc.want)
			}
			for _, suggestion := range result.Suggestions {
				if suggestion.Description == "" {
					t.Errorf("suggestion %q has no description", suggestion.Value)
				}
			}
		})
	}

	for _, lang := range []string{"en", "es"} {
		for _, mod := range []string{"main", "knowledge", "hide", "reveal"} {
			key := "help.mod.mcp.show." + mod
			if got := i18n.T(lang, key, nil); got == key || got == "" || strings.TrimSpace(got) == "" {
				t.Errorf("%s is missing %s", lang, key)
			}
		}
	}
}
