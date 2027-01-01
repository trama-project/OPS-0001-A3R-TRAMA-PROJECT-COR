package ops

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Backup retention and naming.
const (
	BackupManifestFormat = 1
	backupKeep           = 5
	backupStampLayout    = "20060102-150405"
	backupDirName        = "backup"
)

var backupStampPattern = regexp.MustCompile(`^\d{8}-\d{6}$`)

// BackupFile maps one project-relative source to a file inside the backup.
type BackupFile struct {
	Source string `json:"source"`
	Backup string `json:"backup"`
}

// BackupManifest is the metadata written inside each backup folder.
type BackupManifest struct {
	Format    int          `json:"format"`
	CreatedAt string       `json:"createdAt"`
	Files     []BackupFile `json:"files"`
}

// Backup describes one created backup.
type Backup struct {
	Dir   string
	Files int
}

// CreateBackup copies state, manifest, knowledge and every cloned pointer into
// .trama/backup/<stamp>/ and keeps the five most recent own backups.
func CreateBackup(r gitx.Runner, root string, now time.Time) (Backup, error) {
	root, err := absoluteRoot(root)
	if err != nil {
		return Backup{}, err
	}
	base := filepath.Join(root, ".trama", backupDirName)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return Backup{}, err
	}

	dir := ""
	for {
		candidate := filepath.Join(base, now.Format(backupStampLayout))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			dir = candidate
			break
		}
		now = now.Add(time.Second)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pointers"), 0o755); err != nil {
		return Backup{}, err
	}

	manifest := BackupManifest{Format: BackupManifestFormat, CreatedAt: now.Format(time.RFC3339)}
	add := func(source, backup string) error {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(source)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		dest := filepath.Join(dir, filepath.FromSlash(backup))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := store.WriteRaw(dest, data); err != nil {
			return err
		}
		manifest.Files = append(manifest.Files, BackupFile{Source: source, Backup: backup})
		return nil
	}

	for _, file := range []struct {
		source string
		backup string
	}{
		{".trama/state.json", "state.json"},
		{"loom/loom.json", "loom.json"},
		{"loom/" + loompath.RelFile(loompath.Main, "knowledge.json"), "knowledge.json"},
		{"loom/" + ledger.Path, "ledger.json"},
	} {
		if err := add(file.source, file.backup); err != nil {
			return Backup{}, err
		}
	}

	// Every layer descriptor and every canonical MCP file is versioned content
	// that a migration may rewrite, so it belongs in the backup too.
	loom := filepath.Join(root, "loom")
	if layers, err := os.ReadDir(filepath.Join(loom, loompath.Root)); err == nil {
		for _, layer := range layers {
			if !layer.IsDir() {
				continue
			}
			if layer.Name() != loompath.Main {
				source := "loom/" + loompath.RelFile(layer.Name(), "knowledge.json")
				if err := add(source, "knowledge-"+layer.Name()+".json"); err != nil {
					return Backup{}, err
				}
			}
			mcpDir := loompath.File(loom, layer.Name(), "mcp")
			entries, err := os.ReadDir(mcpDir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
					continue
				}
				source := "loom/" + loompath.RelFile(layer.Name(), "mcp", entry.Name())
				if err := add(source, "mcp/"+layer.Name()+"/"+entry.Name()); err != nil {
					return Backup{}, err
				}
			}
		}
	}

	for _, name := range manifestRepoNames(root) {
		source := "repos/" + name + "/.trama-loomref.json"
		if err := add(source, "pointers/"+name+".json"); err != nil {
			return Backup{}, err
		}
	}

	if err := store.WriteJSON(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		return Backup{}, err
	}
	if err := pruneBackups(base); err != nil {
		return Backup{}, err
	}
	return Backup{Dir: dir, Files: len(manifest.Files)}, nil
}

// RestoreBackup copies every recorded file back. Pointers go through guard;
// project files use the atomic store.
func RestoreBackup(r gitx.Runner, root, dir string) error {
	root, err := absoluteRoot(root)
	if err != nil {
		return err
	}
	var manifest BackupManifest
	if err := store.ReadJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return err
	}
	for _, file := range manifest.Files {
		data, err := store.ReadRaw(filepath.Join(dir, filepath.FromSlash(file.Backup)))
		if err != nil {
			return err
		}
		source := filepath.Join(root, filepath.FromSlash(file.Source))
		if isPointerSource(file.Source) {
			g := guard.New(r, filepath.Dir(source))
			if err := g.RestorePointer(data); err != nil {
				return err
			}
			continue
		}
		if err := store.WriteRaw(source, data); err != nil {
			return err
		}
	}
	return nil
}

// manifestRepoNames reads the repo names without validating the manifest, so a
// backup works even while a migration is pending.
func manifestRepoNames(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
	if err != nil {
		return nil
	}
	var manifest struct {
		Repos []struct {
			Name string `json:"name"`
		} `json:"repos"`
	}
	if json.Unmarshal(data, &manifest) != nil {
		return nil
	}
	names := make([]string, 0, len(manifest.Repos))
	for _, repo := range manifest.Repos {
		if repo.Name != "" {
			names = append(names, repo.Name)
		}
	}
	return names
}

// pruneBackups removes only folders that match the stamp pattern and contain a
// readable Trama backup manifest. Foreign folders are never touched.
func pruneBackups(base string) error {
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var own []string
	for _, entry := range entries {
		if !entry.IsDir() || !backupStampPattern.MatchString(entry.Name()) {
			continue
		}
		var manifest BackupManifest
		if err := store.ReadJSON(filepath.Join(base, entry.Name(), "manifest.json"), &manifest); err != nil {
			continue
		}
		if manifest.Format > 0 {
			own = append(own, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(own)))
	for i := backupKeep; i < len(own); i++ {
		if err := os.RemoveAll(filepath.Join(base, own[i])); err != nil {
			return err
		}
	}
	return nil
}

func isPointerSource(source string) bool {
	return strings.HasPrefix(source, "repos/") && strings.HasSuffix(source, "/.trama-loomref.json")
}

// isPointerPath recognizes a pointer by name when the caller holds an absolute
// path (Pending reports absolute paths).
func isPointerPath(path string) bool {
	return filepath.Base(path) == ".trama-loomref.json"
}

// WarningConfigWrite is the non-blocking notice when the migrated global
// configuration cannot be written; the project migration is kept.
const WarningConfigWrite = "W_CONFIG_WRITE_FAILED"

// mcpArgsHaveMalformedRef reports whether a pending MCP file has an argument
// with a ${ that does not open a ${NAME} reference. It never returns the value.
func mcpArgsHaveMalformedRef(raw []byte) bool {
	var doc struct {
		Args []string `json:"args"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}
	for _, arg := range doc.Args {
		if mcp.HasMalformedRef(arg) {
			return true
		}
	}
	return false
}

// MigrateOptions are the inputs of project :migrate.
type MigrateOptions struct {
	Root        string
	DryRun      bool
	Interactive bool
	URLPolicy   urlnorm.Policy
	Now         time.Time
	// ConfigPath is the global config.json path; empty skips the global config.
	ConfigPath string
}

// MigrateFile is one file of the migration plan.
type MigrateFile struct {
	Kind string
	Path string
	From formatid.ID
	To   formatid.ID
}

// MigrateResult reports the plan, the backup and the re-materialization.
type MigrateResult struct {
	Backup          string
	Files           []MigrateFile
	Migrated        int
	UpToDate        bool
	Agents          int
	Entries         int
	Warnings        []materialize.Warning
	PushWarnings    []Warning
	LoomUnpublished bool
	// NetworkPending reports that --dry-run skipped the remote check, which
	// will run when the migration is applied.
	NetworkPending bool
}

// MigrateProject backs up the project and applies every pending migration.
// It refuses a dirty or behind loom, and restores the backup on a write error.
func MigrateProject(r gitx.Runner, opts MigrateOptions) (MigrateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MigrateResult{}, err
	}
	loom := filepath.Join(root, "loom")

	loomURL, err := loomRemote(r, loom)
	if err != nil {
		return MigrateResult{}, err
	}

	files, err := migrate.Default().Pending(root, opts.ConfigPath)
	if err != nil {
		return MigrateResult{}, err
	}
	var pending []migrate.FileStatus
	for _, file := range files {
		if file.Kind == migrate.KindConfig {
			if file.Status == migrate.Newer || file.Status == migrate.Unknown {
				continue // an unknown-family config is ignored
			}
			if file.Status == migrate.NeedsMigration {
				if _, err := config.Load(filepath.Dir(file.Path)); err != nil {
					continue // a damaged config is ignored
				}
			}
		}
		if file.Status == migrate.Newer || file.Status == migrate.Unknown {
			return MigrateResult{}, formaterr.Newer(file.Path, file.Found, file.Supported)
		}
		if file.Status == migrate.NeedsMigration {
			pending = append(pending, file)
		}
	}
	loomPending := false
	for _, file := range pending {
		if isUnderDir(file.Path, loom) {
			loomPending = true
			break
		}
	}
	pointerFormat := migrate.Default().Supported(migrate.KindPointer)

	if len(pending) == 0 {
		result := MigrateResult{UpToDate: true, LoomUnpublished: loomUnpublished(r, loom)}
		if !opts.DryRun {
			retryUnpushedMigrations(r, root, opts, pointerFormat, nil, &result)
		}
		return result, nil
	}

	if loomPending {
		dirty, err := loomDirty(r, loom)
		if err != nil {
			return MigrateResult{}, err
		}
		if dirty {
			return MigrateResult{}, failure.New(failure.CodeLoomDirty, "error.loom.dirty", nil)
		}
		if !opts.DryRun {
			if _, err := r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
				"fetch", "origin"); err != nil {
				return MigrateResult{}, err
			}
			branch, err := currentBranch(r, loom)
			if err != nil {
				return MigrateResult{}, err
			}
			if ref := remoteRef(r, loom, branch); ref != "" {
				if _, behind, err := aheadBehind(r, loom, ref); err != nil {
					return MigrateResult{}, err
				} else if behind > 0 {
					return MigrateResult{}, loomBehindError()
				}
			}
		}
	}

	result := MigrateResult{}
	type change struct {
		file migrate.FileStatus
		data []byte
	}
	var changes []change
	for _, file := range pending {
		raw, err := store.ReadRaw(file.Path)
		if err != nil {
			return result, err
		}
		if file.Kind == migrate.KindMCP && mcpArgsHaveMalformedRef(raw) {
			rel, relErr := filepath.Rel(root, file.Path)
			if relErr != nil {
				rel = file.Path
			}
			name := strings.TrimSuffix(filepath.Base(file.Path), filepath.Ext(file.Path))
			result.Warnings = append(result.Warnings, materialize.Warning{Code: WMCPArgsRef,
				Params: map[string]string{"name": name, "path": filepath.ToSlash(rel)}})
		}
		out, changed, err := migrate.Default().Run(file.Kind, raw)
		if err != nil {
			enrichMCPReposError(err, file.Path)
			return result, err
		}
		if !changed {
			continue
		}
		if err := validateMigrated(out, file.Supported); err != nil {
			return result, err
		}
		changes = append(changes, change{file: file, data: out})
		result.Files = append(result.Files, MigrateFile{
			Kind: file.Kind, Path: file.Path, From: file.Found, To: file.Supported,
		})
	}
	if len(changes) == 0 {
		result.UpToDate = true
		result.LoomUnpublished = loomUnpublished(r, loom)
		if opts.DryRun {
			result.NetworkPending = loomPending
		} else {
			retryUnpushedMigrations(r, root, opts, pointerFormat, nil, &result)
		}
		return result, nil
	}
	result.Migrated = len(changes)
	if opts.DryRun {
		result.NetworkPending = loomPending
		return result, nil
	}

	for _, file := range pending {
		if file.Kind != migrate.KindPointer {
			continue
		}
		dir := filepath.Dir(file.Path)
		g := guard.New(r, dir)
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		if g.RemotePointerCurrent(pointerFormat) {
			return result, failure.New(failure.CodeMigratePending, "error.migrate.pointer_remote",
				map[string]string{"repo": filepath.Base(dir)})
		}
	}

	type pointerChange struct {
		change   change
		guard    *guard.Guard
		repo     string
		previous []byte
	}
	var pointerChanges []pointerChange
	for _, change := range changes {
		if !isPointerPath(change.file.Path) {
			continue
		}
		dir := filepath.Dir(change.file.Path)
		g := guard.New(r, dir)
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		changed, err := g.PreflightMigratedPointer(change.data, loomURL)
		if err != nil {
			return result, err
		}
		if !changed {
			continue
		}
		previous, err := os.ReadFile(change.file.Path)
		if err != nil {
			return result, err
		}
		pointerChanges = append(pointerChanges, pointerChange{
			change: change, guard: g, repo: filepath.Base(dir), previous: previous,
		})
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	backup, err := CreateBackup(r, root, now)
	if err != nil {
		return result, err
	}
	result.Backup = backup.Dir
	fail := func() (MigrateResult, error) {
		_ = RestoreBackup(r, root, backup.Dir)
		return result, restoreFailure(backup.Dir)
	}

	var configChanges []change
	for _, change := range changes {
		if isPointerPath(change.file.Path) {
			continue
		}
		if change.file.Kind == migrate.KindConfig {
			configChanges = append(configChanges, change)
			continue
		}
		if err := store.WriteRaw(change.file.Path, change.data); err != nil {
			return fail()
		}
	}

	type pointerCommit struct {
		guard    *guard.Guard
		repo     string
		previous []byte
	}
	var commits []pointerCommit
	for _, pointer := range pointerChanges {
		changed, err := pointer.guard.WriteMigratedPointer(pointer.change.data, loomURL)
		if err != nil {
			return fail()
		}
		if changed {
			commits = append(commits, pointerCommit{
				guard: pointer.guard, repo: pointer.repo, previous: pointer.previous,
			})
		}
	}
	for i, commit := range commits {
		if err := commit.guard.CommitPointer(guard.SubjectMigrate); err != nil {
			if i == 0 {
				return fail()
			}
			for j := i; j < len(commits); j++ {
				_ = commits[j].guard.RestorePointer(commits[j].previous)
			}
			confirmed := make([]string, 0, i)
			for _, done := range commits[:i] {
				confirmed = append(confirmed, done.repo)
			}
			pending := make([]string, 0, len(commits)-i)
			for _, left := range commits[i:] {
				pending = append(pending, left.repo)
			}
			return result, partialMigrationFailure(backup.Dir, confirmed, pending)
		}
	}
	pushedRepos := map[string]bool{}
	for _, commit := range commits {
		pushedRepos[commit.repo] = true
		pushed, reason, err := commit.guard.PushIfLocked()
		if err != nil {
			result.PushWarnings = append(result.PushWarnings, Warning{
				Code: guard.WarningPushFailed, Params: map[string]string{"repo": commit.repo},
			})
			continue
		}
		if !pushed && reason != "" {
			result.PushWarnings = append(result.PushWarnings, Warning{
				Code: guard.WarningPushSkipped, Reason: reason,
				Params: map[string]string{"repo": commit.repo},
			})
		}
	}
	retryUnpushedMigrations(r, root, opts, pointerFormat, pushedRepos, &result)

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		URLPolicy:            opts.URLPolicy,
		SkipMissing:          true,
		TolerateMissingRepos: true,
	})
	if err != nil {
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	for _, change := range configChanges {
		if err := config.SaveRaw(filepath.Dir(change.file.Path), change.data); err != nil {
			result.Warnings = append(result.Warnings, materialize.Warning{
				Code:   WarningConfigWrite,
				Params: map[string]string{"file": change.file.Path},
			})
		}
	}
	return result, nil
}

// retryUnpushedMigrations looks at repositories without a pointer commit in
// this run and publishes any migration commit that is still unpushed. A
// previous run that failed on a later commit, or a failed push, leaves such a
// commit behind; retrying it makes loom :push + project :migrate, or repeating
// project :migrate once up to date, finish the job.
func retryUnpushedMigrations(r gitx.Runner, root string, opts MigrateOptions, pointerFormat formatid.ID, skip map[string]bool, result *MigrateResult) {
	for _, repo := range manifestRepoNames(root) {
		if skip[repo] {
			continue
		}
		dir := filepath.Join(root, "repos", repo)
		info, statErr := os.Stat(dir)
		if statErr != nil || !info.IsDir() {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(dir, ".trama-loomref.json"))
		if readErr != nil {
			continue
		}
		var header struct {
			Format formatid.ID `json:"format"`
		}
		if json.Unmarshal(raw, &header) != nil || header.Format != pointerFormat {
			continue
		}
		g := guard.New(r, dir)
		g.AllowPrompt(opts.Interactive)
		g.SetURLPolicy(opts.URLPolicy)
		pending, err := g.HasUnpushedMigration()
		if err != nil || !pending {
			continue
		}
		pushed, reason, err := g.PushIfLocked()
		if err != nil {
			result.PushWarnings = append(result.PushWarnings, Warning{
				Code: guard.WarningPushFailed, Params: map[string]string{"repo": repo},
			})
			continue
		}
		if !pushed && reason != "" {
			result.PushWarnings = append(result.PushWarnings, Warning{
				Code: guard.WarningPushSkipped, Reason: reason,
				Params: map[string]string{"repo": repo},
			})
		}
	}
}

// isUnderDir reports whether path is inside dir.
func isUnderDir(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// loomUnpublished reports whether a modified versioned loom format file has a
// working format newer than the one committed in HEAD. Read errors count as
// false and never stop the command.
func loomUnpublished(r gitx.Runner, loom string) bool {
	res, err := r.Run(context.Background(), loom, gitx.Opts{},
		"diff", "--name-only", "-z", "--diff-filter=M", "HEAD")
	if err != nil {
		return false
	}
	for _, rel := range strings.Split(res.Stdout, "\x00") {
		if rel == "" || !isLoomFormatFile(rel) {
			continue
		}
		work, ok := fileFormatAt(filepath.Join(loom, filepath.FromSlash(rel)))
		if !ok {
			continue
		}
		raw, err := gitShow(r, loom, "HEAD", rel)
		if err != nil {
			continue
		}
		head, ok := formatOfBytes(raw)
		if !ok {
			continue
		}
		if formatid.Compare(work, head) > 0 {
			return true
		}
	}
	return false
}

// isLoomFormatFile matches the versioned files that carry a format in the loom.
func isLoomFormatFile(rel string) bool {
	rel = filepath.ToSlash(rel)
	if rel == "loom.json" || rel == ledger.Path {
		return true
	}
	parts := strings.Split(rel, "/")
	if len(parts) == 3 && parts[0] == loompath.Root && parts[2] == "knowledge.json" {
		return true
	}
	if len(parts) == 4 && parts[0] == loompath.Root && parts[2] == "mcp" &&
		strings.EqualFold(filepath.Ext(parts[3]), ".json") {
		return true
	}
	return false
}

func fileFormatAt(path string) (formatid.ID, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return formatid.ID{}, false
	}
	return formatOfBytes(raw)
}

func formatOfBytes(raw []byte) (formatid.ID, bool) {
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return formatid.ID{}, false
	}
	return header.Format, true
}

// enrichMCPReposError adds the server name (the file name) to the migration
// error, which receives only bytes.
func enrichMCPReposError(err error, path string) {
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Code != failure.CodeMigrationMCPRepos {
		return
	}
	if ferr.Params == nil {
		ferr.Params = map[string]string{}
	}
	if ferr.Params["name"] == "" {
		ferr.Params["name"] = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
}

func validateMigrated(data []byte, supported formatid.ID) error {
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format != supported {
		return formaterr.Invalid("migration")
	}
	return nil
}

// restoreFailure is the recovery error wrapper of project :migrate.
func restoreFailure(backup string) *failure.Error {
	return failure.New(failure.CodeMigrateFailed, "error.migrate.failed",
		map[string]string{"backup": backup})
}

// partialMigrationFailure reports a later pointer commit failure: earlier
// commits and migrated files are kept, uncommitted pointers were restored and
// nothing was published.
func partialMigrationFailure(backup string, confirmed, pending []string) *failure.Error {
	return failure.New(failure.CodeMigrateFailed, "error.migrate.partial", map[string]string{
		"backup":    backup,
		"confirmed": strings.Join(confirmed, ", "),
		"pending":   strings.Join(pending, ", "),
	})
}
