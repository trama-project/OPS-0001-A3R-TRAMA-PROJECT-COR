package ops

import (
	"os"
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Join sources accepted by project :join --from.
const (
	FromLoom = "loom"
	FromRepo = "repo"
)

// JoinProjectOptions are the inputs of project :join.
type JoinProjectOptions struct {
	URL         string
	Dir         string // parent of the project folder
	From        string
	Transport   string // ssh, https or empty (URL as written)
	Interactive bool
	Version     string
	URLPolicy   urlnorm.Policy
	// OnDestination runs after the loom manifest is read and before cloning
	// repositories, with the final project path.
	OnDestination func(string)
}

// JoinProjectResult reports the project, the clone attempts and the
// non-blocking notices. A failed clone is reported in Repos, not as a fatal
// error.
type JoinProjectResult struct {
	Root     string
	Loom     string
	Repos    []FetchResult
	Warnings []Warning
}

// JoinProject builds the project in a temporary sibling folder, then moves it
// into place, so a fatal failure leaves nothing half-created.
func JoinProject(r gitx.Runner, opts JoinProjectOptions) (JoinProjectResult, error) {
	dir, err := absoluteRoot(opts.Dir)
	if err != nil {
		return JoinProjectResult{}, err
	}
	if _, err := urlnorm.NormalizeWith(opts.URL, opts.URLPolicy); err != nil {
		return JoinProjectResult{}, err
	}
	if err := checkProjectDestination(r, dir); err != nil {
		return JoinProjectResult{}, err
	}

	conv := newTransportConverter(opts.Transport)
	loomURL := opts.URL
	pointerTempPath := ""
	if opts.From == FromRepo {
		loomURL, pointerTempPath, err = discoverLoomURL(r, dir, opts, conv)
		if err != nil {
			return JoinProjectResult{}, err
		}
		if _, err := urlnorm.NormalizeWith(loomURL, opts.URLPolicy); err != nil {
			return JoinProjectResult{}, err
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return JoinProjectResult{}, err
	}
	work, err := os.MkdirTemp(dir, ".trama-join-*")
	if err != nil {
		return JoinProjectResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			formaterr.ForgetPrefix(work)
			if pointerTempPath != "" {
				formaterr.ForgetPath(pointerTempPath)
			}
			_ = os.RemoveAll(work)
		}
	}()

	loom := filepath.Join(work, "loom")
	if err := cloneRepo(r, dir, conv.URL(loomURL), loom, opts.Interactive); err != nil {
		return JoinProjectResult{}, err
	}
	manifest, err := readLoom(loom, opts.URLPolicy)
	if err != nil {
		return JoinProjectResult{}, err
	}
	if !format.SafeName(manifest.Name) {
		return JoinProjectResult{}, invalidName(manifest.Name)
	}

	dest := filepath.Join(dir, manifest.Name)
	if err := ensureDestinationFree(dest); err != nil {
		return JoinProjectResult{}, err
	}
	if opts.OnDestination != nil {
		opts.OnDestination(dest)
	}

	if err := os.MkdirAll(filepath.Join(work, ".trama", "backup"), 0o755); err != nil {
		return JoinProjectResult{}, err
	}
	if err := os.MkdirAll(filepath.Join(work, "repos"), 0o755); err != nil {
		return JoinProjectResult{}, err
	}
	state := newState(opts.Version)
	if err := state.Validate(); err != nil {
		return JoinProjectResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(work, ".trama", "state.json"), state); err != nil {
		return JoinProjectResult{}, err
	}

	result := JoinProjectResult{
		Root: dest,
		Loom: filepath.Join(dest, "loom"),
	}
	for _, repo := range manifest.Repos {
		target := filepath.Join(work, "repos", repo.Name)
		fetched := FetchResult{
			Name: repo.Name,
			Path: filepath.Join(dest, "repos", repo.Name),
		}
		if err := cloneRepo(r, work, conv.URL(repo.URL), target, opts.Interactive); err != nil {
			fetched.Err = err
		} else {
			fetched.Cloned = true
		}
		result.Repos = append(result.Repos, fetched)
	}

	if err := moveIntoPlace(work, dest); err != nil {
		return JoinProjectResult{}, err
	}
	committed = true
	formaterr.RenamePrefix(work, dest)
	if pointerTempPath != "" {
		if final := joinedPointerPath(dest, manifest, opts.URL, opts.URLPolicy); final != "" {
			formaterr.RenamePath(pointerTempPath, final)
		} else {
			formaterr.ForgetPath(pointerTempPath)
		}
	}
	result.Warnings = conv.warnings
	return result, nil
}

// joinedPointerPath returns the final path of the input repository pointer, or
// "" when the manifest does not clone that repository.
func joinedPointerPath(dest string, manifest format.Manifest, inputURL string, policy urlnorm.Policy) string {
	want, err := urlnorm.NormalizeWith(inputURL, policy)
	if err != nil {
		return ""
	}
	for _, repo := range manifest.Repos {
		if repo.URL == inputURL {
			return filepath.Join(dest, "repos", repo.Name, ".trama-loomref.json")
		}
		got, err := urlnorm.NormalizeWith(repo.URL, policy)
		if err == nil && got == want {
			return filepath.Join(dest, "repos", repo.Name, ".trama-loomref.json")
		}
	}
	return ""
}

// discoverLoomURL clones a code repo in a temporary folder and reads its
// pointer. The clone is discarded: the manifest loop clones it again. It
// returns the pointer path read in the temporary clone so a notice can be
// moved to its final path.
func discoverLoomURL(r gitx.Runner, dir string, opts JoinProjectOptions, conv *transportConverter) (string, string, error) {
	tmp, err := os.MkdirTemp("", "trama-join-repo-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)

	clone := filepath.Join(tmp, "repo")
	if err := cloneRepo(r, tmp, conv.URL(opts.URL), clone, opts.Interactive); err != nil {
		return "", "", err
	}
	pointerPath := filepath.Join(clone, ".trama-loomref.json")
	pointer, err := readRepoPointer(pointerPath, opts.URLPolicy)
	if err != nil {
		formaterr.ForgetPath(pointerPath)
		return "", "", err
	}
	return pointer.Loom, pointerPath, nil
}

// readRepoPointer reads a pointer and validates its URL under policy.
func readRepoPointer(path string, policy urlnorm.Policy) (format.Pointer, error) {
	var pointer format.Pointer
	if err := store.ReadFormatted(path, format.SupportedPointerFormat, &pointer); err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) {
			return pointer, failure.New(failure.CodePointerMissing, "error.pointer.missing", nil)
		}
		return pointer, err
	}
	if pointer.Loom == "" {
		return pointer, formaterr.Invalid(path)
	}
	if err := urlnorm.Validate(pointer.Loom, policy); err != nil {
		return pointer, err
	}
	return pointer, nil
}

// ensureDestinationFree accepts an absent destination or an empty directory.
func ensureDestinationFree(dest string) error {
	info, err := os.Stat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return dirNotEmptyError(dest)
	}

	entries, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return dirNotEmptyError(dest)
	}
	return nil
}

// moveIntoPlace replaces an empty destination with the finished temporary tree.
func moveIntoPlace(work, dest string) error {
	if err := ensureDestinationFree(dest); err != nil {
		return err
	}
	if _, err := os.Stat(dest); err == nil {
		if err := os.Remove(dest); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(work, dest)
}
