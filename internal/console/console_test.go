package console_test

import (
	"os"
	"runtime"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/console"
)

func TestIsTerminalRejectsNonTerminals(t *testing.T) {
	if console.IsTerminal(nil) {
		t.Error("nil was reported as a terminal")
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()
	if console.IsTerminal(r) || console.IsTerminal(w) {
		t.Error("a pipe was reported as a terminal")
	}

	file, err := os.CreateTemp(t.TempDir(), "plain")
	if err != nil {
		t.Fatalf("temp file: %v", err)
	}
	if _, err := file.Write([]byte("data")); err != nil {
		file.Close()
		t.Fatalf("write temp file: %v", err)
	}
	if console.IsTerminal(file) {
		t.Error("a regular file was reported as a terminal")
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close temp file: %v", err)
	}
	if console.IsTerminal(file) {
		t.Error("a closed file was reported as a terminal")
	}

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer devNull.Close()
	if console.IsTerminal(devNull) {
		t.Errorf("%s was reported as a terminal", os.DevNull)
	}
}

func TestIsTerminalAcceptsPTY(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the /dev/ptmx positive check only runs on Linux")
	}
	file, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("/dev/ptmx cannot be opened: %v", err)
	}
	defer file.Close()
	if !console.IsTerminal(file) {
		t.Error("/dev/ptmx was not reported as a terminal")
	}
}

func TestUnclosedQuote(t *testing.T) {
	cases := []struct {
		name string
		line string
		want bool
	}{
		{"empty", ``, false},
		{"closed", `trama loom :push --message "hola mundo"`, false},
		{"open", `trama loom :push --message "hola mundo`, true},
		{"escaped quotes closed", `trama loom :push --message "decir \"hola\""`, false},
		{"escaped quote open", `trama loom :push --message "decir \"hola`, true},
		{"even backslashes close", `trama loom :push --message "C:\ruta\\"`, false},
		{"odd backslashes do not close", `trama loom :push --message "C:\ruta\"`, true},
		{"empty quoted value", `trama loom :push --message ""`, false},
		{"quoted program", `"C:\Program Files\Trama\trama.exe" loom :push --message "hola"`, false},
		{"quoted program and open message", `"C:\Program Files\Trama\trama.exe" loom :push --message "hola`, true},
		{"path ending in backslash", `trama loom :push --message "C:\ruta\`, true},
		{"argument ending in backslash", `trama loom :push --message hola\`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := console.UnclosedQuote(tc.line); got != tc.want {
				t.Errorf("UnclosedQuote(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}
