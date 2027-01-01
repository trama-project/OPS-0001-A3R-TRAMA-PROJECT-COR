package complete_test

import (
	"slices"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/complete"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestPln0037TransportCompletion(t *testing.T) {
	loader := complete.DiskLoader(t.TempDir())
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"join modifiers", []string{"project", ":join", "--"}, []string{"--from", "--dir", "--transport", "--help"}},
		{"join transport value", []string{"project", ":join", "--transport", ""}, []string{"ssh", "https"}},
		{"join transport equals", []string{"project", ":join", "--transport="}, []string{"ssh", "https"}},
		{"join transport prefix", []string{"project", ":join", "--transport", "s"}, []string{"ssh"}},
		{"fetch modifiers", []string{"repo", ":fetch", "--"}, []string{"--transport", "--help"}},
		{"fetch transport value", []string{"repo", ":fetch", "--transport", ""}, []string{"ssh", "https"}},
		{"fetch transport equals", []string{"repo", ":fetch", "--transport=h"}, []string{"https"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := complete.Complete("en", tc.args, loader)
			values := suggestionValues(result)
			if !slices.Equal(values, tc.want) {
				t.Errorf("values = %v, want %v", values, tc.want)
			}
			if result.Directive != complete.DirectiveNone {
				t.Errorf("directive = %q, want %q", result.Directive, complete.DirectiveNone)
			}
			for _, suggestion := range result.Suggestions {
				if suggestion.Description == "" {
					t.Errorf("suggestion %q has no description", suggestion.Value)
				}
			}
		})
	}

	if got := i18n.T("en", "complete.value.ssh", nil); got == "complete.value.ssh" || got == "" {
		t.Errorf("complete.value.ssh missing: %q", got)
	}
	if got := i18n.T("es", "complete.value.https", nil); got == "complete.value.https" || got == "" {
		t.Errorf("complete.value.https missing: %q", got)
	}
	if got := i18n.T("en", "help.mod.project.join.transport", nil); got == "help.mod.project.join.transport" || got == "" {
		t.Errorf("help.mod.project.join.transport missing: %q", got)
	}
	if got := i18n.T("es", "help.mod.repo.fetch.transport", nil); got == "help.mod.repo.fetch.transport" || got == "" {
		t.Errorf("help.mod.repo.fetch.transport missing: %q", got)
	}
}
