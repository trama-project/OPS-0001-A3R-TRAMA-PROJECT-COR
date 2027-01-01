package guard

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

func writeUnknownPointer(t *testing.T, dir, loom string) (string, []byte) {
	t.Helper()
	path := filepath.Join(dir, pointerFile)
	content := []byte(`{"format":"casimir-1","loom":"` + loom + `"}`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path, content
}

func requireFamilyUnknown(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected E_FORMAT_NEWER, got nil")
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Code != failure.CodeFormatNewer || ferr.Key != "error.format.family_unknown" {
		t.Fatalf("error = %#v, want family_unknown", err)
	}
}

func TestGuardRefusesUnknownPointerWritesAndDelete(t *testing.T) {
	r := newRunner(t)
	loom := "https://github.com/x/loom"
	cases := []struct {
		name string
		run  func(dir string) error
	}{
		{
			name: "write existing",
			run: func(dir string) error {
				_, _, err := New(r, dir).WritePointer(validPointer(loom))
				return err
			},
		},
		{
			name: "remove",
			run: func(dir string) error {
				_, err := New(r, dir).RemovePointer(loom)
				return err
			},
		},
		{
			name: "relocate",
			run: func(dir string) error {
				_, err := New(r, dir).RelocatePointer(loom, "https://github.com/x/other")
				return err
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := newRepo(t, r)
			path, content := writeUnknownPointer(t, dir, loom)
			requireFamilyUnknown(t, tc.run(dir))
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(after, content) {
				t.Errorf("pointer changed: %q, %v", after, err)
			}
		})
	}
}
