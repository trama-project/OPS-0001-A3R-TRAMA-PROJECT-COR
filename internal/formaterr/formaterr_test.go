package formaterr_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
)

var (
	cherenkov1 = formatid.ID{Family: "cherenkov", Version: 1}
	cherenkov2 = formatid.ID{Family: "cherenkov", Version: 2}
	casimir1   = formatid.ID{Family: "casimir", Version: 1}
	alpha1     = formatid.ID{Family: "alpha", Version: 1}
)

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code || ferr.Key != key {
		t.Errorf("error = %s/%s, want %s/%s", ferr.Code, ferr.Key, code, key)
	}
}

func TestCheckReadAcceptsUnknownFamily(t *testing.T) {
	if err := formaterr.CheckRead("x", casimir1, cherenkov1); err != nil {
		t.Errorf("unknown family CheckRead = %v, want nil", err)
	}
	if err := formaterr.CheckRead("x", cherenkov2, cherenkov1); err == nil {
		t.Error("newer known family CheckRead accepted")
	} else {
		requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
	}
	requireFailure(t, formaterr.CheckRead("x", formatid.ID{}, cherenkov1),
		failure.CodeFormatInvalid, "error.format.invalid")
	requireFailure(t, formaterr.Check("x", casimir1, cherenkov1),
		failure.CodeFormatNewer, "error.format.family_unknown")
}

func TestNoticesDedupeGroupAndDrain(t *testing.T) {
	formaterr.Reset()
	formaterr.Note("/p/loom.json", casimir1, cherenkov1)
	formaterr.Note("/p/loom.json", casimir1, cherenkov1)
	formaterr.Note("/p/./loom.json", casimir1, cherenkov1)
	formaterr.Note("/p/a.json", alpha1, cherenkov1)
	formaterr.Note("/p/knowledge/main/knowledge.json", casimir1, cherenkov1)
	formaterr.Note("/p/known.json", cherenkov1, cherenkov1)

	notices := formaterr.Drain()
	if len(notices) != 2 {
		t.Fatalf("notices = %+v, want two families", notices)
	}
	if notices[0].Family != "alpha" || len(notices[0].Files) != 1 || notices[0].Files[0] != filepath.Clean("/p/a.json") {
		t.Errorf("alpha notice = %+v", notices[0])
	}
	if notices[1].Family != "casimir" || notices[1].Supported != "cherenkov-1" {
		t.Errorf("casimir notice = %+v", notices[1])
	}
	if len(notices[1].Files) != 2 ||
		notices[1].Files[0] != filepath.Clean("/p/knowledge/main/knowledge.json") ||
		notices[1].Files[1] != filepath.Clean("/p/loom.json") {
		t.Errorf("casimir files = %v", notices[1].Files)
	}
	if again := formaterr.Drain(); len(again) != 0 {
		t.Errorf("Drain did not clear: %+v", again)
	}
	formaterr.Note("/p/loom.json", casimir1, cherenkov1)
	formaterr.Reset()
	if again := formaterr.Drain(); len(again) != 0 {
		t.Errorf("Reset did not clear: %+v", again)
	}
}
