//go:build !linux && !windows

package console

import "os"

// isTerminal only exists so the package compiles on other systems; Trama only
// supports Linux and Windows.
func isTerminal(*os.File) bool {
	return false
}
