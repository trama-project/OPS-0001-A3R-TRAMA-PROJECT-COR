// Package formaterr builds the format errors shared by every command. A newer
// format and an unknown family are reported in one place so each path behaves
// the same way. It also keeps the notices of readable unknown-family files so
// the CLI can warn once per command and family.
package formaterr

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"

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

// CheckRead rejects a zero format as invalid and a known family greater than
// supported as newer. An unknown family passes so the caller can decode it
// strictly and note it; a newer version of a known family still stops.
func CheckRead(file string, found, supported formatid.ID) error {
	if found.IsZero() {
		return Invalid(file)
	}
	if formatid.KnownFamily(found.Family) && formatid.Compare(found, supported) > 0 {
		return Newer(file, found, supported)
	}
	return nil
}

// Notice is one warning about files of an unknown format family.
type Notice struct {
	Family    string
	Files     []string
	Supported string
}

type noticeState struct {
	family    string
	supported string
	files     map[string]bool
}

var (
	noticesMu sync.Mutex
	notices   = map[string]*noticeState{}
	pathOwner = map[string]string{}
)

// Note records one readable file of an unknown family. Repeated files are
// deduplicated by their cleaned path; one notice is kept per family. The
// supported format is optional; when omitted the current project format
// cherenkov-1 is named.
func Note(file string, found formatid.ID, supported ...formatid.ID) {
	if file == "" || formatid.KnownFamily(found.Family) {
		return
	}
	supportedText := ""
	if len(supported) > 0 {
		supportedText = supported[0].String()
	} else {
		supportedText = "cherenkov-1"
	}
	clean := filepath.Clean(file)
	noticesMu.Lock()
	defer noticesMu.Unlock()

	if family, ok := pathOwner[clean]; ok {
		if family == found.Family {
			if state := notices[family]; state != nil {
				state.files[clean] = true
			}
			return
		}
		if state := notices[family]; state != nil {
			delete(state.files, clean)
			if len(state.files) == 0 {
				delete(notices, family)
			}
		}
	}

	state := notices[found.Family]
	if state == nil {
		state = &noticeState{
			family:    found.Family,
			supported: supportedText,
			files:     map[string]bool{},
		}
		notices[found.Family] = state
	} else if state.supported == "" {
		state.supported = supportedText
	}
	state.files[clean] = true
	pathOwner[clean] = found.Family
}

// moveLocked moves one recorded file path to another. An empty newPath drops
// the file from the registry. The caller holds noticesMu.
func moveLocked(oldPath, newPath string) {
	if oldPath == "" {
		return
	}
	oldPath = filepath.Clean(oldPath)
	family, ok := pathOwner[oldPath]
	if !ok {
		return
	}
	state := notices[family]
	delete(pathOwner, oldPath)
	if state != nil {
		delete(state.files, oldPath)
	}
	if newPath == "" {
		if state != nil && len(state.files) == 0 {
			delete(notices, family)
		}
		return
	}
	newPath = filepath.Clean(newPath)
	if newPath == oldPath {
		if state != nil {
			state.files[oldPath] = true
		}
		pathOwner[oldPath] = family
		return
	}
	if newPath == "" {
		return
	}
	if owner, exists := pathOwner[newPath]; exists && owner != family {
		if other := notices[owner]; other != nil {
			delete(other.files, newPath)
			if len(other.files) == 0 {
				delete(notices, owner)
			}
		}
	}
	if state != nil {
		state.files[newPath] = true
		pathOwner[newPath] = family
	} else {
		delete(pathOwner, newPath)
	}
}

// RenamePath moves a recorded notice from oldPath to newPath, if present. It
// is used when a file read in a temporary folder ends up somewhere else, such
// as project :join.
func RenamePath(oldPath, newPath string) {
	noticesMu.Lock()
	defer noticesMu.Unlock()
	moveLocked(oldPath, newPath)
}

// ForgetPath removes one recorded file path from the notices.
func ForgetPath(path string) {
	noticesMu.Lock()
	defer noticesMu.Unlock()
	moveLocked(path, "")
}

// pathUnder reports whether path is strictly inside dir.
func pathUnder(path, dir string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

// RenamePrefix moves every recorded file under oldDir to the same relative
// path under newDir.
func RenamePrefix(oldDir, newDir string) {
	if oldDir == "" || newDir == "" {
		return
	}
	oldDir = filepath.Clean(oldDir)
	newDir = filepath.Clean(newDir)
	noticesMu.Lock()
	defer noticesMu.Unlock()
	var moves [][2]string
	for path := range pathOwner {
		if rel, ok := pathUnder(path, oldDir); ok {
			moves = append(moves, [2]string{path, filepath.Join(newDir, rel)})
		}
	}
	for _, move := range moves {
		moveLocked(move[0], move[1])
	}
}

// ForgetPrefix removes every recorded file under dir from the notices.
func ForgetPrefix(dir string) {
	if dir == "" {
		return
	}
	dir = filepath.Clean(dir)
	noticesMu.Lock()
	defer noticesMu.Unlock()
	var paths []string
	for path := range pathOwner {
		if _, ok := pathUnder(path, dir); ok {
			paths = append(paths, path)
		}
	}
	for _, path := range paths {
		moveLocked(path, "")
	}
}

// Reset forgets every recorded notice. The CLI calls it once per command.
func Reset() {
	noticesMu.Lock()
	defer noticesMu.Unlock()
	notices = map[string]*noticeState{}
	pathOwner = map[string]string{}
}

// Drain returns the recorded notices sorted by family and file, and clears
// the registry.
func Drain() []Notice {
	noticesMu.Lock()
	defer noticesMu.Unlock()

	families := make([]string, 0, len(notices))
	for family := range notices {
		families = append(families, family)
	}
	sort.Strings(families)
	out := make([]Notice, 0, len(families))
	for _, family := range families {
		state := notices[family]
		files := make([]string, 0, len(state.files))
		for file := range state.files {
			files = append(files, file)
		}
		sort.Strings(files)
		out = append(out, Notice{Family: state.family, Files: files, Supported: state.supported})
	}
	notices = map[string]*noticeState{}
	pathOwner = map[string]string{}
	return out
}
