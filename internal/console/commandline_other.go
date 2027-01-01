//go:build !windows

package console

// CommandLine is only available on Windows.
func CommandLine() (string, bool) {
	return "", false
}
