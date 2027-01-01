package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
)

var cherenkov1 = formatid.ID{Family: "cherenkov", Version: 1}

func TestDecodeFormattedUnknownFamily(t *testing.T) {
	formaterr.Reset()
	path := filepath.Join(t.TempDir(), "loom.json")
	var got sample
	if err := DecodeFormatted([]byte(`{"format":"casimir-1","name":"x"}`), path, cherenkov1, &got); err != nil {
		t.Fatalf("DecodeFormatted unknown family = %v, want readable", err)
	}
	if got.Name != "x" || got.Format.Family != "casimir" {
		t.Errorf("decoded = %+v", got)
	}
	notices := formaterr.Drain()
	if len(notices) != 1 || notices[0].Family != "casimir" || len(notices[0].Files) != 1 || notices[0].Files[0] != path {
		t.Errorf("notices = %+v", notices)
	}
}

func TestDecodeFormattedUnreadableUnknownFamilyIsNewer(t *testing.T) {
	formaterr.Reset()
	path := filepath.Join(t.TempDir(), "loom.json")
	cases := []string{
		`{"format":"casimir-1","name":"x","extra":true}`,
		`{"format":"casimir-1","name":1}`,
		`{"format":"casimir-1","name":"x"} trailing`,
	}
	for _, content := range cases {
		var got sample
		err := DecodeFormatted([]byte(content), path, cherenkov1, &got)
		requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
	}
	if notices := formaterr.Drain(); len(notices) != 0 {
		t.Errorf("unreadable unknown files were noted: %+v", notices)
	}
}

func TestEnsureWritableChecksOnlyExistingHeaders(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	if err := EnsureWritable(missing); err != nil {
		t.Fatalf("missing file EnsureWritable = %v", err)
	}
	known := filepath.Join(dir, "known.json")
	if err := os.WriteFile(known, []byte(`{"format":"cherenkov-1","name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureWritable(known); err != nil {
		t.Fatalf("known EnsureWritable = %v", err)
	}
	unknown := filepath.Join(dir, "unknown.json")
	content := []byte(`{"format":"casimir-1","name":"x"}`)
	if err := os.WriteFile(unknown, content, 0o644); err != nil {
		t.Fatal(err)
	}
	requireFailure(t, EnsureWritable(unknown), failure.CodeFormatNewer, "error.format.family_unknown")
	after, err := os.ReadFile(unknown)
	if err != nil || !bytes.Equal(after, content) {
		t.Errorf("EnsureWritable changed the file: %q, %v", after, err)
	}
	newer := filepath.Join(dir, "newer.json")
	if err := os.WriteFile(newer, []byte(`{"format":"cherenkov-2","name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureWritable(newer); err != nil {
		t.Errorf("EnsureWritable(cherenkov-2) = %v, want nil: reads and pending scans stop newer versions", err)
	}
}

func TestWriteJSONRefusesUnknownFamily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loom.json")
	original := []byte(`{"format":"casimir-1","name":"old"}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	requireFailure(t, WriteJSON(path, sample{Format: cherenkov1, Name: "new"}),
		failure.CodeFormatNewer, "error.format.family_unknown")
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, original) {
		t.Errorf("WriteJSON changed the file: %q, %v", after, err)
	}
}
