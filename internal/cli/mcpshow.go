package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
)

// mcpShowRevealError rejects --reveal with --json and when stdout is not a
// real terminal. It runs before opening the project, reading files or
// reading variable values.
func mcpShowRevealError(action grammar.Action, stdout io.Writer, jsonMode bool) error {
	if action.Mod("reveal") != "true" {
		return nil
	}
	if jsonMode {
		return failure.New(failure.CodeMCPReveal, "error.mcp.reveal.json", nil)
	}
	if !stdoutIsTerminal(stdout) {
		return failure.New(failure.CodeMCPReveal, "error.mcp.reveal.not_terminal", nil)
	}
	return nil
}

// mcpShowLayer returns the knowledge layer filter of mcp :show, or empty for
// every layer. --main is the main layer.
func mcpShowLayer(action grammar.Action) string {
	if action.Mod("main") == "true" {
		return "main"
	}
	if value, ok := action.Modifiers["knowledge"]; ok {
		return value
	}
	return ""
}

// escapeTerminalValue escapes control and format characters (Unicode Cc and
// Cf) for a terminal line. Invalid UTF-8 bytes become \xNN.
func escapeTerminalValue(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); {
		r, size := utf8.DecodeRuneInString(value[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, value[i])
			i++
			continue
		}
		switch r {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
				if r <= 0xFFFF {
					fmt.Fprintf(&b, `\u%04x`, r)
				} else {
					fmt.Fprintf(&b, `\U%08x`, r)
				}
			} else {
				b.WriteRune(r)
			}
		}
		i += size
	}
	return b.String()
}
