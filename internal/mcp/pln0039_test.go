package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
)

func TestLoadEntriesReadableUnknownFamilyNotes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.json")
	content := `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp"}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	formaterr.Reset()
	defs, invalid, err := LoadEntries(dir)
	if err != nil {
		t.Fatalf("LoadEntries = %v, want readable", err)
	}
	if len(defs) != 1 || len(invalid) != 0 || defs[0].Def.Name != "server" {
		t.Fatalf("defs = %+v invalid = %+v", defs, invalid)
	}
	notices := formaterr.Drain()
	if len(notices) != 1 || notices[0].Family != "casimir" || len(notices[0].Files) != 1 || notices[0].Files[0] != path {
		t.Errorf("notices = %+v", notices)
	}
}

func TestLoadEntriesUnreadableUnknownFamilyIsNewer(t *testing.T) {
	cases := map[string]string{
		"extra field": `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp","extra":true}`,
		"wrong type":  `{"format":"casimir-1","type":"remote","url":1}`,
		"invalid":     `{"format":"casimir-1","type":"remote","url":"https://example.com/mcp","headers":{"A":"literal"}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "server.json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			formaterr.Reset()
			_, invalid, err := LoadEntries(dir)
			if err == nil {
				t.Fatalf("LoadEntries = invalid %+v, want E_FORMAT_NEWER", invalid)
			}
			ferr, ok := err.(*failure.Error)
			if !ok || ferr.Code != failure.CodeFormatNewer || ferr.Key != "error.format.family_unknown" {
				t.Errorf("error = %#v, want family_unknown", err)
			}
			if len(invalid) != 0 {
				t.Errorf("unreadable unknown family became invalid: %+v", invalid)
			}
		})
	}
}

func TestParseNamedUnknownFamily(t *testing.T) {
	formaterr.Reset()
	path := filepath.Join(t.TempDir(), "server.json")
	def, err := ParseNamed(path, []byte(`{"format":"casimir-1","type":"local","command":"npx"}`))
	if err != nil || def.Format.Family != "casimir" {
		t.Fatalf("ParseNamed readable = %+v, %v", def, err)
	}
	if notices := formaterr.Drain(); len(notices) != 1 {
		t.Errorf("notices = %+v", notices)
	}
	_, err = ParseNamed(path, []byte(`{"format":"casimir-1","type":"local","command":"npx","extra":true}`))
	if ferr, ok := err.(*failure.Error); !ok || ferr.Key != "error.format.family_unknown" {
		t.Errorf("ParseNamed unreadable = %#v, want family_unknown", err)
	}
}
