package installer

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
)

const (
	releaseTableStart = "# >>> trama release table >>>"
	releaseTableEnd   = "# <<< trama release table <<<"
)

func extractReleaseTable(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var rows []string
	inTable := false
	starts, ends := 0, 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == releaseTableStart {
			starts++
			inTable = true
			continue
		}
		if trimmed == releaseTableEnd {
			ends++
			inTable = false
			continue
		}
		if inTable && trimmed != "" {
			rows = append(rows, trimmed)
		}
	}
	if starts != 1 || ends != 1 {
		t.Fatalf("%s: release table markers = %d/%d, want 1/1", path, starts, ends)
	}
	return rows
}

func TestReleaseTablesIdenticalAndCurrent(t *testing.T) {
	shTable := extractReleaseTable(t, filepath.Join(testRepoRoot, "install.sh"))
	psTable := extractReleaseTable(t, filepath.Join(testRepoRoot, "install.ps1"))
	if strings.Join(shTable, "\n") != strings.Join(psTable, "\n") {
		t.Fatalf("release tables differ:\ninstall.sh:\n%s\ninstall.ps1:\n%s", strings.Join(shTable, "\n"), strings.Join(psTable, "\n"))
	}
	if len(shTable) == 0 {
		t.Fatal("release table is empty")
	}
	expected := []string{
		"1.0.0 legacy 1 1 - 1 1 - 1",
		"1.0.1 legacy 1 1 - 1 1 - 1",
		"1.1.0 legacy 1 1 1 1 1 - 1",
		"1.2.0 legacy 1 1 1 1 1 - 1",
		"1.2.1 legacy 1 1 1 1 1 1 1",
		"1.3.1 legacy 2 1 2 1 1 1 1",
		"1.3.2 legacy 2 1 2 1 1 1 1",
		"1.4.0 legacy 2 1 2 1 1 1 1",
		"1.5.0 legacy 2 1 2 1 1 1 1",
		"1.5.1 legacy 2 1 2 1 1 1 1",
		"1.5.2 legacy 2 1 2 1 1 1 1",
		"1.6.0 legacy 2 1 2 1 1 1 1",
		"1.6.1 legacy 2 1 2 1 1 1 1",
		"1.6.2 legacy 2 1 2 1 1 1 1",
		"1.7.0 legacy 2 1 2 1 1 1 1",
		"2.0.0 cherenkov 1 1 1 1 1 1 1",
		"2.1.0 cherenkov 1 1 1 1 1 1 1",
	}
	if strings.Join(shTable, "\n") != strings.Join(expected, "\n") {
		t.Fatalf("release table does not match the plan:\ngot:\n%s\nwant:\n%s", strings.Join(shTable, "\n"), strings.Join(expected, "\n"))
	}

	last := strings.Fields(shTable[len(shTable)-1])
	if len(last) != 9 {
		t.Fatalf("last row fields = %d, want 9: %q", len(last), shTable[len(shTable)-1])
	}
	version, family := last[0], last[1]
	wantVersion := firstChangelogVersion(t)
	if version != wantVersion {
		t.Errorf("last release version = %q, first CHANGELOG section = %q", version, wantVersion)
	}
	column := map[string]formatid.ID{}
	for i, name := range []string{"loom", "knowledge", "mcp", "pointer", "state", "ledger", "config"} {
		raw := last[2+i]
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			t.Fatalf("last row %s = %q, want positive integer", name, raw)
		}
		column[name] = formatid.ID{Family: family, Version: n}
	}
	checks := []struct {
		name string
		got  formatid.ID
		want formatid.ID
	}{
		{"loom", column["loom"], format.SupportedManifestFormat},
		{"knowledge", column["knowledge"], format.SupportedKnowledgeFormat},
		{"mcp", column["mcp"], mcp.SupportedFormat},
		{"pointer", column["pointer"], format.SupportedPointerFormat},
		{"state", column["state"], format.SupportedStateFormat},
		{"ledger", column["ledger"], ledger.SupportedFormat},
		{"config", column["config"], config.SupportedFormat},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("last row %s = %s, supported = %s", check.name, check.got.String(), check.want.String())
		}
	}
}

func firstChangelogVersion(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testRepoRoot, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^## \[([^\]]+)\]`)
	match := re.FindStringSubmatch(string(data))
	if match == nil {
		t.Fatal("CHANGELOG.md has no ## [version] section")
	}
	return match[1]
}
