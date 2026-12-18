package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDocsContainEveryCode(t *testing.T) {
	root := repoRoot(t)
	codes := map[string]bool{"W_MIGRATE_PENDING": true}
	pattern := regexp.MustCompile(`"([EW]_[A-Z0-9_]+)"`)
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			codes[match[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"docs/en/errors.md", "docs/es/errors.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for code := range codes {
			if !strings.Contains(string(data), code) {
				t.Errorf("%s does not document %s", rel, code)
			}
		}
	}
}

func codeUnits(content string) []string {
	var units []string
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			units = append(units, line)
		}
	}
	inline := regexp.MustCompile("`([^`\\n]+)`")
	for _, match := range inline.FindAllStringSubmatch(content, -1) {
		units = append(units, match[1])
	}
	return units
}

var tramaWordPattern = regexp.MustCompile(`\btrama\b`)

func extractTramaCommands(content string) []string {
	var commands []string
	for _, unit := range codeUnits(content) {
		for _, line := range strings.Split(strings.ReplaceAll(unit, "\r\n", "\n"), "\n") {
			locs := tramaWordPattern.FindAllStringIndex(line, -1)
			for i, loc := range locs {
				end := len(line)
				if i+1 < len(locs) {
					end = locs[i+1][0]
				}
				rest := strings.TrimSpace(line[loc[1]:end])
				if rest != "" {
					commands = append(commands, "trama "+rest)
				}
			}
		}
	}
	return commands
}

func normalizeDocToken(token string) string {
	token = strings.TrimLeft(token, "(`\"'[{")
	return strings.TrimRight(token, ".,;:!?`\"'()]{}")
}

func globalFlagAfterSubject(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 || normalizeDocToken(fields[0]) != "trama" {
		return ""
	}
	tokens := fields[1:]
	i := 0
	for i < len(tokens) {
		token := normalizeDocToken(tokens[i])
		if token == "" || strings.HasPrefix(token, "#") {
			return ""
		}
		if token == "--lang" {
			i += 2
			continue
		}
		if strings.HasPrefix(token, "--lang=") || token == "--json" || token == "--colorfull" || token == "--offcolor" || token == "--version" {
			i++
			continue
		}
		if strings.HasPrefix(token, "-") || strings.HasPrefix(token, "/") {
			i++
			continue
		}
		break
	}
	if i >= len(tokens) {
		return ""
	}
	for j := i + 1; j < len(tokens); j++ {
		token := normalizeDocToken(tokens[j])
		if token == "" || strings.HasPrefix(token, "#") {
			break
		}
		if token == "--json" || token == "--lang" || strings.HasPrefix(token, "--lang=") ||
			token == "--colorfull" || token == "--offcolor" || token == "--version" {
			return token
		}
	}
	return ""
}

func TestDocsUseGlobalFlagsBeforeSubject(t *testing.T) {
	root := repoRoot(t)
	var files []string
	readmes, err := filepath.Glob(filepath.Join(root, "README*.md"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, readmes...)
	err = filepath.WalkDir(filepath.Join(root, "docs"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".md") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(filepath.Join(root, ".github", "ISSUE_TEMPLATE"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, command := range extractTramaCommands(string(data)) {
			if flag := globalFlagAfterSubject(command); flag != "" {
				rel, _ := filepath.Rel(root, file)
				t.Errorf("%s: command %q puts global flag %s after the subject", filepath.ToSlash(rel), command, flag)
			}
		}
	}
}

func TestDocsAreValidUTF8(t *testing.T) {
	root := repoRoot(t)
	docs := filepath.Join(root, "docs")
	err := filepath.WalkDir(docs, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
			t.Errorf("%s starts with a UTF-8 BOM", rel)
		}
		if !utf8.Valid(data) {
			t.Errorf("%s is not valid UTF-8", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDocsContainEveryAction(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"docs/en/commands.md", "docs/es/commands.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for subject, actions := range grammar.Commands {
			for action := range actions {
				if !strings.Contains(text, subject+" :"+action) && !strings.Contains(text, ":"+action) {
					t.Errorf("%s does not document %s :%s", rel, subject, action)
				}
			}
		}
	}
}

func TestDocsLinksExist(t *testing.T) {
	root := repoRoot(t)
	linkPattern := regexp.MustCompile(`\]\(([^)]+)\)`)
	var files []string
	for _, rel := range []string{"README.md", "README.es.md"} {
		files = append(files, filepath.Join(root, rel))
	}
	for _, dir := range []string{"docs/en", "docs/es"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
				files = append(files, filepath.Join(root, filepath.FromSlash(dir), entry.Name()))
			}
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range linkPattern.FindAllStringSubmatch(string(data), -1) {
			target := match[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			target = strings.SplitN(target, "#", 2)[0]
			path := filepath.Join(filepath.Dir(file), filepath.FromSlash(target))
			if _, err := os.Stat(path); err != nil {
				rel, _ := filepath.Rel(root, file)
				t.Errorf("%s links to missing %s", rel, match[1])
			}
		}
	}
}
