// Package store reads and writes the JSON format files.
//
// Reads are strict: unknown fields, truncated documents and trailing data are
// errors. ReadFormatted peeks at "format" before the strict decode, so a newer
// format is reported as E_FORMAT_NEWER even when it adds unknown fields.
// Writes are atomic: a temporary file in the same directory is synced and then
// renamed over the destination, so a failure never leaves a partial file.
// os.Rename replaces an existing destination on Windows (MoveFileEx with
// MOVEFILE_REPLACE_EXISTING) and on Unix.
package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
)

// renameFile is a seam for the atomic-write test.
var renameFile = os.Rename

// ReadRaw returns the bytes of path, mapping a missing file to
// E_STORE_NOT_FOUND and other failures to E_STORE_READ.
func ReadRaw(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, failure.New(failure.CodeStoreNotFound, "error.store.not_found",
				map[string]string{"file": path})
		}
		return nil, storeRead(path)
	}
	return data, nil
}

// ReadJSON decodes path into v with DisallowUnknownFields.
func ReadJSON(path string, v any) error {
	data, err := ReadRaw(path)
	if err != nil {
		return err
	}
	return decodeStrict(data, path, v)
}

// ReadFormatted reads path in two steps: first it peeks at the non-strict
// "format" field, then it applies the strict decode. A newer format with new
// fields is E_FORMAT_NEWER, not an unknown-field error.
func ReadFormatted(path string, supported formatid.ID, v any) error {
	data, err := ReadRaw(path)
	if err != nil {
		return err
	}
	return DecodeFormatted(data, path, supported, v)
}

// DecodeFormatted validates the bytes of a format file already read, such as
// one obtained from a remote object with git show. name is used in errors. A
// file of an unknown family is decoded with the same strict rules: if it fits,
// it is used and noted; if not, it is E_FORMAT_NEWER.
func DecodeFormatted(data []byte, name string, supported formatid.ID, v any) error {
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format.IsZero() {
		// A valid unknown-family header followed by trailing data still names
		// its family; the strict decode below turns it into E_FORMAT_NEWER.
		var peek struct {
			Format formatid.ID `json:"format"`
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		if err := dec.Decode(&peek); err != nil || peek.Format.IsZero() ||
			formatid.KnownFamily(peek.Format.Family) {
			return formaterr.Invalid(name)
		}
		header.Format = peek.Format
	}
	if !formatid.KnownFamily(header.Format.Family) {
		if err := decodeStrict(data, name, v); err != nil {
			return formaterr.Newer(name, header.Format, supported)
		}
		formaterr.Note(name, header.Format, supported)
		return nil
	}
	if err := formaterr.Check(name, header.Format, supported); err != nil {
		return err
	}
	return decodeStrict(data, name, v)
}

// displayedSupported only fills the {supported} parameter when an unknown
// family is refused. EnsureWritable never compares versions: reads and the
// pending scan already stop a newer version of a known family.
var displayedSupported = formatid.ID{Family: "cherenkov", Version: 1}

// EnsureWritable refuses to write or delete a file that exists and carries a
// format of an unknown family. Missing files are allowed. Only the header is
// inspected; newer versions of a known family are stopped by the reads and the
// pending scan, so each file type can keep moving to its own newer version.
func EnsureWritable(paths ...string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return storeRead(path)
		}
		var header struct {
			Format formatid.ID `json:"format"`
		}
		if err := json.Unmarshal(data, &header); err != nil || header.Format.IsZero() {
			continue
		}
		if !formatid.KnownFamily(header.Format.Family) {
			return formaterr.Newer(path, header.Format, displayedSupported)
		}
	}
	return nil
}

func decodeStrict(data []byte, path string, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return formaterr.Invalid(path)
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return formaterr.Invalid(path)
	}

	return nil
}

// WriteJSON writes v as two-space JSON with a final newline, atomically. It
// refuses to replace a file of an unknown format family as a last line.
func WriteJSON(path string, v any) error {
	if err := EnsureWritable(path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return storeWrite(path)
	}
	data = append(data, '\n')

	return WriteRaw(path, data)
}

// WriteRaw writes data atomically, replacing the destination if it exists.
func WriteRaw(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return storeWrite(path)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return storeWrite(path)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return storeWrite(path)
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Close(); err != nil {
		return storeWrite(path)
	}

	if err := renameFile(tmpName, path); err != nil {
		return storeWrite(path)
	}
	cleanup = false
	return nil
}

func storeRead(path string) *failure.Error {
	return failure.New(failure.CodeStoreRead, "error.store.read", map[string]string{"file": path})
}

func storeWrite(path string) *failure.Error {
	return failure.New(failure.CodeStoreWrite, "error.store.write", map[string]string{"file": path})
}
