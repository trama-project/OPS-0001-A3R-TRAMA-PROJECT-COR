// Package formaterr builds the format errors shared by every command. A newer
// format and an unknown family are reported in one place so each path behaves
// the same way.
package formaterr

import (
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
)

// Invalid returns E_FORMAT_INVALID naming file.
func Invalid(file string) *failure.Error {
	return failure.New(failure.CodeFormatInvalid, "error.format.invalid",
		map[string]string{"file": file})
}

// Newer returns E_FORMAT_NEWER for found against supported. A well-formed
// format of an unknown family uses error.format.family_unknown.
func Newer(file string, found, supported formatid.ID) *failure.Error {
	if !formatid.KnownFamily(found.Family) {
		return failure.New(failure.CodeFormatNewer, "error.format.family_unknown", map[string]string{
			"file":      file,
			"found":     found.String(),
			"family":    found.Family,
			"supported": supported.String(),
		})
	}
	return failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
		"file":      file,
		"found":     found.String(),
		"supported": supported.String(),
	})
}

// Check rejects a zero format as invalid and an unknown family or a format
// greater than supported as newer.
func Check(file string, found, supported formatid.ID) error {
	if found.IsZero() {
		return Invalid(file)
	}
	if !formatid.KnownFamily(found.Family) || formatid.Compare(found, supported) > 0 {
		return Newer(file, found, supported)
	}
	return nil
}
