package cli

import (
	"embed"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
)

//go:embed scripts/completion.ps1 scripts/completion.bash scripts/completion.zsh scripts/completion.fish
var completionFiles embed.FS

var completionScriptNames = map[string]string{
	"powershell": "scripts/completion.ps1",
	"bash":       "scripts/completion.bash",
	"zsh":        "scripts/completion.zsh",
	"fish":       "scripts/completion.fish",
}

// completionShells lists the supported shells in display order.
var completionShells = []string{"powershell", "bash", "zsh", "fish"}

// completionScript returns the embedded registration script of shell.
func completionScript(shell string) (string, bool) {
	name, ok := completionScriptNames[shell]
	if !ok {
		return "", false
	}
	data, err := completionFiles.ReadFile(name)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// runConfigCompletion prints the registration script of one shell on stdout.
func runConfigCompletion(action grammar.Action, lang string, p *ui.Printer) int {
	shell := ""
	if action.Arg != nil {
		shell = *action.Arg
	}
	script, ok := completionScript(shell)
	if !ok {
		return fail(p, lang, failure.New(failure.CodeCLIInvalidValue, "error.cli.invalid_value",
			map[string]string{"flag": "config :completion", "value": shell}))
	}
	p.Info(strings.TrimRight(script, "\n"))
	return 0
}
