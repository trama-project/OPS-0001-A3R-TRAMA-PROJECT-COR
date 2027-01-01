package migrate_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

func registerFictitiousFamilies(t *testing.T) {
	t.Helper()
	if err := formatid.RegisterFamily("alpha", "cherenkov"); err != nil {
		t.Fatal(err)
	}
	if err := formatid.RegisterFamily("beta", "alpha"); err != nil {
		formatid.UnregisterFamily("alpha")
		t.Fatal(err)
	}
	t.Cleanup(func() {
		formatid.UnregisterFamily("beta")
		formatid.UnregisterFamily("alpha")
	})
}

func formatStep(from, to formatid.ID, marker string) migrate.Migration {
	return migrate.Migration{
		From: from,
		To:   to,
		Apply: func(data []byte) ([]byte, error) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, err
			}
			doc["format"] = to.String()
			trace, _ := doc["trace"].([]any)
			doc["trace"] = append(trace, marker)
			return json.Marshal(doc)
		},
	}
}

func TestAddImmediateSuccessors(t *testing.T) {
	registerFictitiousFamilies(t)
	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	alpha1 := formatid.ID{Family: "alpha", Version: 1}
	alpha2 := formatid.ID{Family: "alpha", Version: 2}
	beta1 := formatid.ID{Family: "beta", Version: 1}

	r := migrate.NewRegistry()
	r.SetSupported("test", beta1)

	if err := r.Add("test", formatStep(cherenkov1, alpha1, "a1")); err != nil {
		t.Fatalf("same version jump from the predecessor family: %v", err)
	}
	if err := r.Add("test", formatStep(alpha1, alpha2, "a2")); err != nil {
		t.Fatalf("next version of the same family: %v", err)
	}
	if err := r.Add("test", formatStep(alpha2, beta1, "b1")); err != nil {
		t.Fatalf("jump to the successor family: %v", err)
	}

	duplicate := migrate.Migration{
		From:  cherenkov1,
		To:    alpha1,
		Apply: func(data []byte) ([]byte, error) { return data, nil },
	}
	if err := r.Add("test", duplicate); err == nil {
		t.Error("Add accepted a duplicate source")
	}

	cases := []struct {
		name string
		from formatid.ID
		to   formatid.ID
	}{
		{"skip same family version", formatid.Legacy(1), formatid.Legacy(3)},
		{"same family version 2 skip", alpha1, formatid.ID{Family: "alpha", Version: 3}},
		{"family jump from a non predecessor", cherenkov1, beta1},
		{"family jump to version 2", alpha1, formatid.ID{Family: "beta", Version: 2}},
		{"unknown source family", formatid.ID{Family: "gone", Version: 1}, alpha1},
		{"unknown target family", alpha1, formatid.ID{Family: "gamma", Version: 1}},
		{"zero source", formatid.ID{}, alpha1},
		{"nil apply", alpha1, alpha2},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apply := func(data []byte) ([]byte, error) { return data, nil }
			if tc.name == "nil apply" {
				apply = nil
			}
			r2 := migrate.NewRegistry()
			err := r2.Add("test", migrate.Migration{From: tc.from, To: tc.to, Apply: apply})
			if err == nil {
				t.Errorf("case %d: Add accepted %s -> %s", i, tc.from.String(), tc.to.String())
			}
		})
	}
}

func TestRunAcrossTwoFictitiousFamilies(t *testing.T) {
	registerFictitiousFamilies(t)
	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	alpha1 := formatid.ID{Family: "alpha", Version: 1}
	alpha2 := formatid.ID{Family: "alpha", Version: 2}
	beta1 := formatid.ID{Family: "beta", Version: 1}

	r := migrate.NewRegistry()
	r.SetSupported("test", beta1)
	for _, step := range []migrate.Migration{
		formatStep(cherenkov1, alpha1, "a1"),
		formatStep(alpha1, alpha2, "a2"),
		formatStep(alpha2, beta1, "b1"),
	} {
		if err := r.Add("test", step); err != nil {
			t.Fatal(err)
		}
	}

	out, changed, err := r.Run("test", []byte(`{"format":"cherenkov-1"}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}
	var doc testDoc
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != beta1 {
		t.Errorf("format = %s, want beta-1", doc.Format.String())
	}
	if !strings.Contains(string(out), `"format":"beta-1"`) {
		t.Errorf("named format was not written as text: %s", out)
	}
	if len(doc.Trace) != 3 || doc.Trace[0] != "a1" || doc.Trace[1] != "a2" || doc.Trace[2] != "b1" {
		t.Errorf("trace = %v, want [a1 a2 b1]", doc.Trace)
	}

	again, changed, err := r.Run("test", out)
	if err != nil || changed {
		t.Fatalf("second Run: changed=%v err=%v", changed, err)
	}
	if string(again) != string(out) {
		t.Error("a current named document changed")
	}

	status, err := r.Check("test", alpha1)
	if err != nil || status != migrate.NeedsMigration {
		t.Errorf("Check(alpha-1) = %v, %v; want NeedsMigration", status, err)
	}
	status, err = r.Check("test", beta1)
	if err != nil || status != migrate.UpToDate {
		t.Errorf("Check(beta-1) = %v, %v; want UpToDate", status, err)
	}
	_, err = r.Check("test", formatid.ID{Family: "beta", Version: 2})
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestRunMissingAndBrokenFamilySteps(t *testing.T) {
	registerFictitiousFamilies(t)
	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	alpha1 := formatid.ID{Family: "alpha", Version: 1}
	beta1 := formatid.ID{Family: "beta", Version: 1}

	r := migrate.NewRegistry()
	r.SetSupported("test", beta1)
	if err := r.Add("test", formatStep(cherenkov1, alpha1, "a1")); err != nil {
		t.Fatal(err)
	}
	_, _, err := r.Run("test", []byte(`{"format":"cherenkov-1"}`))
	requireFailure(t, err, failure.CodeMigrateMissing, "error.migrate.missing")
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Params["from"] != "alpha-1" {
		t.Errorf("missing params = %+v, want from alpha-1", ferr)
	}

	r2 := migrate.NewRegistry()
	r2.SetSupported("test", beta1)
	if err := r2.Add("test", migrate.Migration{
		From: alpha1,
		To:   beta1,
		Apply: func(data []byte) ([]byte, error) {
			return []byte(`{"format":"alpha-2"}`), nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	_, _, err = r2.Run("test", []byte(`{"format":"alpha-1"}`))
	requireFailure(t, err, failure.CodeMigrateBroken, "error.migrate.broken")
	ferr = nil
	if !errors.As(err, &ferr) || ferr.Params["from"] != "alpha-1" {
		t.Errorf("broken params = %+v, want from alpha-1", ferr)
	}
}

func TestUnknownFamilyForEveryKind(t *testing.T) {
	unknown := formatid.ID{Family: "casimir", Version: 1}
	data := []byte(`{"format":"casimir-1"}`)
	kinds := []string{
		migrate.KindManifest, migrate.KindKnowledge, migrate.KindMCP, migrate.KindLedger,
		migrate.KindPointer, migrate.KindState, migrate.KindConfig,
	}
	r := migrate.NewRegistry()
	for _, kind := range kinds {
		t.Run("check "+kind, func(t *testing.T) {
			_, err := r.Check(kind, unknown)
			requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal("not a failure error")
			}
			if ferr.Params["family"] != "casimir" || ferr.Params["found"] != "casimir-1" ||
				ferr.Params["supported"] != r.Supported(kind).String() || ferr.Params["file"] != kind {
				t.Errorf("params = %+v", ferr.Params)
			}
		})
		t.Run("run "+kind, func(t *testing.T) {
			_, _, err := r.Run(kind, data)
			requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
		})
	}
}
