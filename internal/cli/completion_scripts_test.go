package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestCompletionScriptsPerShell(t *testing.T) {
	env := envFrom(map[string]string{})
	checks := map[string][]string{
		"powershell": {"Register-ArgumentCompleter -Native -CommandName trama", "CompletionResult", "__complete"},
		"bash":       {"complete -o nospace -F", "compgen -f", "compgen -d", "__complete"},
		"zsh":        {"compdef", "_describe", "_files", "_files -/", "__complete"},
		"fish":       {"complete -c trama -f -a", "__fish_complete_path", "__fish_complete_directories", "__complete"},
	}
	for _, shell := range completionShells {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"config", ":completion", shell}, env, &stdout, &stderr)
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("config :completion %s = %q/%q/%d", shell, stdout.String(), stderr.String(), code)
		}
		script := stdout.String()
		if strings.TrimSpace(script) == "" {
			t.Errorf("%s script is empty", shell)
		}
		for _, needle := range append([]string{":files", ":dirs", ":none"}, checks[shell]...) {
			if !strings.Contains(script, needle) {
				t.Errorf("%s script does not contain %q", shell, needle)
			}
		}
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", ":completion", "cmd"}, env, &stdout, &stderr)
	want := errLine(i18n.T("en", "error.cli.invalid_value", map[string]string{"flag": "config :completion", "value": "cmd"}))
	if code != 2 || stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("unknown shell = %q/%q/%d, want /%q/2", stdout.String(), stderr.String(), code, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"--json", "config", ":completion", "bash"}, env, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("--json config :completion = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Shell  string `json:"shell"`
			Script string `json:"script"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil || !envelope.OK ||
		envelope.Data.Shell != "bash" || !strings.Contains(envelope.Data.Script, "__complete") {
		t.Errorf("json envelope = %+v, err=%v", envelope, err)
	}
}
