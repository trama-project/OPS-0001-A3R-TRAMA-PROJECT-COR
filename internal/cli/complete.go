package cli

import (
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/complete"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
)

// runComplete implements the hidden `trama __complete <words...>` command used
// by the shell completion scripts. It always exits 0, writes one
// "value<TAB>description" line per suggestion and a final directive line, and
// never writes to stderr or changes anything.
func runComplete(words []string, env func(string) string, stdout io.Writer) int {
	lang := completeLanguage(env)
	root := ""
	if cwd, err := os.Getwd(); err == nil {
		if found, err := project.Locate(cwd); err == nil {
			root = found
		}
	}
	result := complete.Complete(lang, words, complete.DiskLoader(root))
	for _, suggestion := range result.Suggestions {
		fmt.Fprintf(stdout, "%s\t%s\n", suggestion.Value, suggestion.Description)
	}
	directive := result.Directive
	if directive == "" {
		directive = complete.DirectiveNone
	}
	fmt.Fprintln(stdout, directive)
	return 0
}

// completeLanguage resolves the active language without printing warnings.
func completeLanguage(env func(string) string) string {
	configured := ""
	if dir, err := config.Dir(runtime.GOOS, env); err == nil {
		if cfg, err := config.Load(dir); err == nil {
			configured = cfg.Lang
		}
	}
	lang, _ := config.ResolveLang("", env("TRAMA_LANG"), configured)
	return lang
}
