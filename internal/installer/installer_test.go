package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	testDistDir  string
	testBinPath  string
	testBinName  string
	testInstall  string
	testRepoRoot string
)

func TestMain(m *testing.M) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testRepoRoot = root
	testInstall = filepath.Join(root, "install.sh")
	dist, err := os.MkdirTemp("", "trama-installer-dist-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testDistDir = dist
	arch := runtime.GOARCH
	switch runtime.GOOS {
	case "windows":
		testBinName = "trama-windows-" + arch + ".exe"
	case "linux":
		testBinName = "trama-linux-" + arch
	default:
		testBinName = "trama-" + runtime.GOOS + "-" + arch
	}
	if prebuilt := os.Getenv("TRAMA_TEST_DIST"); prebuilt != "" {
		testDistDir = prebuilt
		testBinPath = filepath.Join(prebuilt, testBinName)
		if _, err := os.Stat(testBinPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		code := m.Run()
		os.Exit(code)
	}
	testBinPath = filepath.Join(dist, testBinName)
	cmd := exec.Command("go", "build", "-o", testBinPath, "./cmd/trama")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build trama: %v\n%s", err, out)
		os.RemoveAll(dist)
		os.Exit(1)
	}
	data, err := os.ReadFile(testBinPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.RemoveAll(dist)
		os.Exit(1)
	}
	sum := sha256.Sum256(data)
	sums := hex.EncodeToString(sum[:]) + "  " + testBinName + "\n"
	if err := os.WriteFile(filepath.Join(dist, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.RemoveAll(dist)
		os.Exit(1)
	}
	testInstall = filepath.Join(root, "install.sh")
	code := m.Run()
	os.RemoveAll(dist)
	os.Exit(code)
}

var _ = testInstall

func cleanEnv(remove []string, overrides map[string]string) []string {
	removed := map[string]bool{}
	for _, key := range remove {
		removed[strings.ToUpper(key)] = true
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		idx := strings.IndexByte(entry, '=')
		if idx < 0 {
			continue
		}
		key := entry[:idx]
		if removed[strings.ToUpper(key)] {
			continue
		}
		env = append(env, entry)
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

func envList(overrides map[string]string) []string {
	remove := []string{
		"TRAMA_INSTALL_DIR", "TRAMA_DOWNLOAD_BASE", "TRAMA_COMPLETION", "TRAMA_VERSION",
		"TRAMA_FAMILY", "TRAMA_FORMATS",
		"TRAMA_TEST_PROFILE", "TRAMA_TEST_PROFILE_PS51", "TRAMA_TEST_PROFILE_PWSH",
		"CI", "SHELL", "ZDOTDIR", "XDG_CONFIG_HOME",
	}
	return cleanEnv(remove, overrides)
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func removeBlockBytes(data []byte, start, end string, crlf bool) []byte {
	// Remove the marker lines and the block lines between them from raw bytes,
	// keeping everything else byte for byte. Used to compare foreign content
	// before and after installer operations.
	sep := "\n"
	if crlf {
		sep = "\r\n"
	}
	lines := splitBytesLines(data)
	out := make([]byte, 0, len(data))
	inBlock := false
	for _, line := range lines {
		text := strings.TrimRight(string(line), "\r\n")
		trimmed := strings.TrimSpace(text)
		if trimmed == start {
			inBlock = true
			continue
		}
		if inBlock {
			if trimmed == end {
				inBlock = false
			}
			continue
		}
		out = append(out, line...)
	}
	_ = sep
	return out
}

func splitBytesLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			lines = append(lines, data[start:i+1])
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, data[start:])
	}
	return lines
}

func countBlockMarkers(data []byte, marker string) int {
	n := 0
	for _, line := range splitBytesLines(data) {
		text := strings.TrimSpace(strings.TrimRight(string(line), "\r\n"))
		if text == marker {
			n++
		}
	}
	return n
}

func outputLines(output string) []string {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	return strings.Split(normalized, "\n")
}

func hasOutputLine(output, want string) bool {
	for _, line := range outputLines(output) {
		if line == want {
			return true
		}
	}
	return false
}

func hasOutputLinePrefix(output, prefix string) bool {
	for _, line := range outputLines(output) {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func assertBlockMessageLayout(t *testing.T, output string) {
	t.Helper()
	if !hasOutputLinePrefix(output, "Tab completion cannot be enabled: ") &&
		!hasOutputLinePrefix(output, "trama install: Tab completion cannot be enabled: ") {
		t.Errorf("block message part 1 (reason) is not on its own line:\n%s", output)
	}
	if !hasOutputLine(output, "Nothing was installed or changed: the binary, PATH and profile are untouched.") {
		t.Errorf("block message part 2 (nothing changed) is not on its own line:\n%s", output)
	}
	if !hasOutputLinePrefix(output, "To continue, fix the condition and run the installer again, or install without tab completion by answering no (or set TRAMA_COMPLETION=no).") {
		t.Errorf("block message part 4 (how to continue) is not on its own line:\n%s", output)
	}
	for _, line := range outputLines(output) {
		if strings.Contains(line, "Tab completion cannot be enabled:") && strings.Contains(line, "Nothing was installed or changed") {
			t.Errorf("block message is still collapsed into one line:\n%s", output)
		}
	}
}
