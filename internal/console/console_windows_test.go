//go:build windows

package console_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/console"
)

type helperResult struct {
	Args        []string `json:"args"`
	CommandLine string   `json:"command_line"`
	HasLine     bool     `json:"has_line"`
	Unclosed    bool     `json:"unclosed"`
}

// TestMain turns the test binary into the helper program when the environment
// variable names an output file. The helper writes its arguments and the raw
// command line reported by console.CommandLine.
func TestMain(m *testing.M) {
	if out := os.Getenv("TRAMA_CONSOLE_HELPER_OUT"); out != "" {
		line, ok := console.CommandLine()
		result := helperResult{
			Args:        os.Args[1:],
			CommandLine: line,
			HasLine:     ok,
			Unclosed:    console.UnclosedQuote(line),
		}
		data, err := json.Marshal(result)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := os.WriteFile(out, data, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func helperEnvironment(t *testing.T, out string) []string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	return append(os.Environ(),
		"TRAMA_CONSOLE_HELPER="+exe,
		"TRAMA_CONSOLE_HELPER_OUT="+out,
	)
}

func readHelperResult(t *testing.T, path string) helperResult {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read helper result: %v", err)
	}
	var result helperResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("parse helper result %q: %v", string(data), err)
	}
	return result
}

func runPowerShellHelper(t *testing.T, script string) helperResult {
	t.Helper()
	exe, err := exec.LookPath("powershell")
	if err != nil {
		t.Skip("Windows PowerShell 5.1 is not installed")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "result.json")
	scriptPath := filepath.Join(dir, "run.ps1")
	// The script is UTF-8 with BOM so Windows PowerShell 5.1 reads accents.
	content := "\xef\xbb\xbf" + strings.ReplaceAll(script, "\n", "\r\n")
	if err := os.WriteFile(scriptPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cmd := exec.Command(exe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
	cmd.Env = helperEnvironment(t, out)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("powershell -File %s: %v\n%s", scriptPath, err, output)
	}
	return readHelperResult(t, out)
}

func TestPowerShellMultilineMessageAndCommandLine(t *testing.T) {
	result := runPowerShellHelper(t, `$ErrorActionPreference = 'Stop'
& "$env:TRAMA_CONSOLE_HELPER" --message 'línea uno
línea dos áéíóú
línea tres \"comillas\"'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
`)
	if !result.HasLine || result.CommandLine == "" {
		t.Fatalf("CommandLine = %q, %v", result.CommandLine, result.HasLine)
	}
	if result.Unclosed {
		t.Errorf("UnclosedQuote(%q) = true, want false", result.CommandLine)
	}
	if len(result.Args) != 2 || result.Args[0] != "--message" {
		t.Fatalf("args = %q", result.Args)
	}
	got := strings.ReplaceAll(result.Args[1], "\r\n", "\n")
	got = strings.ReplaceAll(got, "\r", "\n")
	want := "línea uno\nlínea dos áéíóú\nlínea tres \"comillas\""
	if got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	if !strings.Contains(result.CommandLine, "línea uno") {
		t.Errorf("command line lost the message: %q", result.CommandLine)
	}
}

func TestPowerShellSingleQuotedMessage(t *testing.T) {
	result := runPowerShellHelper(t, `$ErrorActionPreference = 'Stop'
& "$env:TRAMA_CONSOLE_HELPER" --message 'mensaje simple con acentos áéíóú y $literal'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
`)
	if !result.HasLine || result.CommandLine == "" {
		t.Fatalf("CommandLine = %q, %v", result.CommandLine, result.HasLine)
	}
	if result.Unclosed {
		t.Errorf("UnclosedQuote(%q) = true, want false", result.CommandLine)
	}
	if len(result.Args) != 2 || result.Args[0] != "--message" || result.Args[1] != "mensaje simple con acentos áéíóú y $literal" {
		t.Errorf("args = %q", result.Args)
	}
}

func TestCmdUnclosedQuoteDetected(t *testing.T) {
	exe, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("cmd.exe is not available")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "result.json")
	scriptPath := filepath.Join(dir, "run.cmd")
	script := `@echo off` + "\r\n" + `"%TRAMA_CONSOLE_HELPER%" --message "` + "\r\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cmd := exec.Command(exe, "/d", "/c", scriptPath)
	cmd.Env = helperEnvironment(t, out)
	output, err := cmd.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("cmd.exe /c %s: %v\n%s", scriptPath, err, output)
		}
	}
	result := readHelperResult(t, out)
	if !result.HasLine || result.CommandLine == "" {
		t.Fatalf("CommandLine = %q, %v", result.CommandLine, result.HasLine)
	}
	if !result.Unclosed {
		t.Errorf("UnclosedQuote(%q) = false, want true (args %q)", result.CommandLine, result.Args)
	}
}
