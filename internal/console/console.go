// Package console reports whether a file is a real terminal and inspects the
// Windows command line for balanced quotes. It only uses the standard library.
package console

import "os"

// IsTerminal reports whether f is a real terminal. Nil, closed files, regular
// files, devices such as /dev/null or NUL, and pipes are not terminals.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	return isTerminal(f)
}

// UnclosedQuote reports whether cmdline ends inside a double-quoted argument.
// It follows the Windows argument rules of os/exec_windows.go readNextArg:
// backslashes before a quote are grouped in pairs and "" inside quotes is
// handled as in the Go runtime. It is pure and identical on every system.
func UnclosedQuote(cmdline string) bool {
	inQuote := false
	nslash := 0
	for i := 0; i < len(cmdline); i++ {
		c := cmdline[i]
		switch c {
		case ' ', '\t':
			if !inQuote {
				nslash = 0
				continue
			}
			nslash = 0
		case '"':
			if nslash%2 == 0 {
				if inQuote && i+1 < len(cmdline) && cmdline[i+1] == '"' {
					i++
				}
				inQuote = !inQuote
			}
			nslash = 0
		case '\\':
			nslash++
		default:
			nslash = 0
		}
	}
	return inQuote
}
