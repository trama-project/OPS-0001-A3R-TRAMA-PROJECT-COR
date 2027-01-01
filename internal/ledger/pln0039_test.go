package ledger_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
)

func writeLedger(t *testing.T, content string) string {
	t.Helper()
	loom := t.TempDir()
	path := filepath.Join(loom, filepath.FromSlash(ledger.Path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return loom
}

func TestLedgerReadsReadableUnknownFamily(t *testing.T) {
	formaterr.Reset()
	loom := writeLedger(t, `{"format":"casimir-1","entries":[]}`)
	value, err := ledger.Load(loom)
	if err != nil {
		t.Fatalf("Load unknown family = %v, want readable", err)
	}
	if value.Format.Family != "casimir" || value.Format.Version != 1 {
		t.Errorf("format = %s", value.Format.String())
	}
	notices := formaterr.Drain()
	if len(notices) != 1 || notices[0].Family != "casimir" {
		t.Errorf("notices = %+v", notices)
	}
}

func TestLedgerUnreadableUnknownFamilyIsNewer(t *testing.T) {
	formaterr.Reset()
	loom := writeLedger(t, `{"format":"casimir-1","entries":[],"extra":true}`)
	_, err := ledger.Load(loom)
	if err == nil {
		t.Fatal("Load extra field: expected E_FORMAT_NEWER")
	}
	ferr, ok := err.(*failure.Error)
	if !ok || ferr.Code != failure.CodeFormatNewer || ferr.Key != "error.format.family_unknown" {
		t.Errorf("error = %#v, want family_unknown", err)
	}
}

func TestLedgerInvalidShapeUnknownFamilyIsNewer(t *testing.T) {
	loom := writeLedger(t, `{"format":"casimir-1","entries":[{"path":"../x"}]}`)
	_, err := ledger.Load(loom)
	if err == nil {
		t.Fatal("Load invalid entry: expected E_FORMAT_NEWER")
	}
	ferr, ok := err.(*failure.Error)
	if !ok || ferr.Code != failure.CodeFormatNewer || ferr.Key != "error.format.family_unknown" {
		t.Errorf("error = %#v, want family_unknown", err)
	}
}

func TestLedgerSaveRefusesUnknownFamily(t *testing.T) {
	loom := writeLedger(t, `{"format":"casimir-1","entries":[]}`)
	path := filepath.Join(loom, filepath.FromSlash(ledger.Path))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	value := ledger.Ledger{Format: ledger.SupportedFormat}
	err = ledger.Save(loom, value)
	if err == nil {
		t.Fatal("Save over unknown family: expected E_FORMAT_NEWER")
	}
	ferr, ok := err.(*failure.Error)
	if !ok || ferr.Code != failure.CodeFormatNewer || ferr.Key != "error.format.family_unknown" {
		t.Errorf("error = %#v, want family_unknown", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) {
		t.Errorf("Save changed the ledger: %q, %v", after, err)
	}
}
