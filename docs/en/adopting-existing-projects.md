# Adopting an existing project

This guide moves a team that already has repositories, agent instruction files
and perhaps an old v0.0.0 instance into a Trama project. Warnings come first:
read the checklist before creating the project, because Trama cannot repair
some situations by itself.

## 1. Before starting: pre-flight checklist

- [ ] **Local excludes.** `.git/info/exclude` is not copied by `git clone`.
  Inspect the old clone's `<repo>/.git/info/exclude` (PowerShell:
  `Get-Content .git/info/exclude`; bash: `cat .git/info/exclude`) and move
  anything that must be shared into the repository's `.gitignore`.
- [ ] **Pointers from another loom.** Look for `.trama-loomref.json` in every
  repository. In PowerShell:
  `Get-ChildItem -Recurse -Force -Filter .trama-loomref.json`; in bash:
  `find . -name .trama-loomref.json`. If a pointer names another loom,
  `repo :add` answers `E_POINTER_FOREIGN` (see point 2).
- [ ] **Old hand-written paths in the knowledge**, such as `.agents/`. Search
  the old knowledge folder before importing (PowerShell: `Get-ChildItem -Recurse
  -File <folder> | Select-String -Pattern '\.agents/'`; bash: `grep -R
  "\.agents/" .`) and correct them while normalizing (point 8).
- [ ] **Symlinks and junctions of the old structure.** The importer skips them
  with `W_IMPORT_LINK_SKIPPED`: import from the real folder. Remove a link or
  junction without deleting its destination. Never run `Remove-Item -Recurse`
  on a junction; inspect it first with `Get-Item <path> | Format-List
  LinkType,Target` in PowerShell, or `ls -l <path>` in bash, and remove only the
  link itself.
- [ ] **Agent files already committed in the repositories.** Trama never
  overwrites them (`W_TARGET_TRACKED`): clean them after importing and
  publishing (point 9).
- [ ] **Old clones before deleting them.** Check uncommitted changes
  (`git status`), stashes (`git stash list`), commits not pushed
  (`git log --branches --not --remotes`) and loose files outside the
  repositories (deployment kits, workspaces). Keep a backup copy before
  deleting anything.

## 2. Old pointers

If a repository already has `.trama-loomref.json` from another loom,
`repo :add` answers `E_POINTER_FOREIGN`.

If that other loom is discarded, remove the pointer with a normal commit:

PowerShell:

```powershell
git rm .trama-loomref.json
git commit -m "chore: remove foreign loom pointer"
```

bash:

```bash
git rm .trama-loomref.json
git commit -m "chore: remove foreign loom pointer"
```

If it is the same loom with a different URL, relocate it with
`trama loom :relocate --from "<old-url>" "<new-url>"` (see
[import-and-migration.md](import-and-migration.md)).

## 3. Create the project and add the repositories

Create an **empty** remote repository for the loom (no README, no license).
Then, outside any git repository:

PowerShell:

```powershell
trama project :new --loom-remote "<loom-url>" demo
Set-Location demo
```

bash:

```bash
trama project :new --loom-remote "<loom-url>" demo
cd demo
```

Add each code repository:

PowerShell:

```powershell
trama repo :add "<repo-url>"
```

bash:

```bash
trama repo :add "<repo-url>"
```

An existing clone placed at `repos/<name>` is adopted instead of cloned again.
The adoption succeeds only when that directory is a git repository (`git
rev-parse --git-dir` succeeds) and its `origin` normalizes to the same URL
passed to `repo :add`; otherwise Trama stops with `E_REPO_EXISTS` and touches
nothing. After adopting, `repo :add` writes and commits the pointer.

## 4. Choose knowledge layers

Use `main` for what every repository shares and one layer per repository or
group of repositories:

PowerShell:

```powershell
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
```

bash:

```bash
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
```

## 5. Import existing knowledge

Each source is imported **once**, into a **single** layer: never run the main
alternative and the layer alternative over the same repository or folder. Choose
one of these two alternatives for knowledge and always run `--dry-run` first.

### Common knowledge in `main` (without `--into`)

PowerShell, plan:

```powershell
trama knowledge :import --from repo --clean no --dry-run api
trama knowledge :import --from path --dry-run "<old-knowledge-folder>"
```

bash, plan:

```bash
trama knowledge :import --from repo --clean no --dry-run api
trama knowledge :import --from path --dry-run "<old-knowledge-folder>"
```

PowerShell, real import:

```powershell
trama knowledge :import --from repo --clean no api
trama knowledge :import --from path "<old-knowledge-folder>"
```

bash, real import:

```bash
trama knowledge :import --from repo --clean no api
trama knowledge :import --from path "<old-knowledge-folder>"
```

### Knowledge of one repository in its layer (`--into "backend"`)

PowerShell, plan:

```powershell
trama knowledge :import --from repo --clean no --dry-run --into "backend" api
trama knowledge :import --from path --dry-run --into "backend" "<old-knowledge-folder>"
```

bash, plan:

```bash
trama knowledge :import --from repo --clean no --dry-run --into "backend" api
trama knowledge :import --from path --dry-run --into "backend" "<old-knowledge-folder>"
```

PowerShell, real import:

```powershell
trama knowledge :import --from repo --clean no --into "backend" api
trama knowledge :import --from path --into "backend" "<old-knowledge-folder>"
```

bash, real import:

```bash
trama knowledge :import --from repo --clean no --into "backend" api
trama knowledge :import --from path --into "backend" "<old-knowledge-folder>"
```

### Documents and tools, separately

Documents and tools are imported apart with `--as documents` or `--as tools`,
also planning with `--dry-run` first:

PowerShell:

```powershell
trama knowledge :import --from path --as documents --dry-run "<old-documents-folder>"
trama knowledge :import --from path --as documents "<old-documents-folder>"
```

bash:

```bash
trama knowledge :import --from path --as documents --dry-run "<old-documents-folder>"
trama knowledge :import --from path --as documents "<old-documents-folder>"
```

`--clean no` keeps the tracked agent files in the repository during the import;
they are not cleaned until after publishing the loom (point 9). Use `--as tools`
for tool folders in the same way.

## 6. MCP servers

A single import reads `.mcp.json`, `opencode.json` and `opencode.jsonc` at the
root of the source. In a v0.0.0 instance it also reads
`adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` and
`adapters/claude/.mcp.json`; the legacy `adapters/opencode/opencode.json`
writes its MCP servers to `knowledge/<layer>/mcp/` and its `permission` to
`knowledge/<layer>/adapters/opencode/opencode.json` on its own. No temporary
folders and no manual permission copy are needed. Review `W_IMPORT_PERMISSIONS`
because imported permissions are active immediately. Unreadable
`opencode.json` files are omitted with `W_MCP_INVALID` and never copied.

Duplicate server names are handled deterministically: identical definitions are
written once, different ones become conflicts under
`context/imported/<source>/mcp/<name>.json` (then `-2`, `-3`…). A server
identical to one already in `main` is not repeated in a layer; a different one
goes to the layer and wins. Only those conflicts and leftover legacy keys still
need review during normalization.

## 7. Skills

With `"skills": ["*"]` in `main`, the lists of the other layers do not restrict
anything. Preview the change with `trama skill :segregate --dry-run`, which shows
the new explicit list for `main` and the skills each repository stops receiving,
then run `trama skill :segregate`. It replaces `"*"` with the pool skills that
no layer selects explicitly (it may become `[]`). If a layer has `"*"` it keeps
receiving the whole pool and is reported with `W_KNOWLEDGE_LAYER_SKILLS_ALL`.
The same warning `W_KNOWLEDGE_SKILLS_ALL` appears in doctor and when assigning
skills to a layer while `main` is still a wildcard.

## 8. Normalize

Open your agent in a repository and run `/cmd-trama-normalize`. Before and
after that, search the imported knowledge for paths from the old structure
(such as `.agents/`) and for template lines in `AGENTS.md` files (for example
"This loom holds") and fix them. Check with `git grep` or `Get-ChildItem
-Recurse -File loom | Select-String -Pattern '\.agents/'`.

## 9. Publish and clean, in that order

Publish the loom first:

PowerShell:

```powershell
trama loom :push
```

bash:

```bash
trama loom :push
```

Only then remove the tracked agent files from each repository with `git rm`,
commit the removal normally (or open a pull request), and re-materialize the
agents with `project :link`:

PowerShell:

```powershell
git rm "<tracked-agent-file>"
git commit -m "chore: remove tracked agent files"
trama project :link
```

bash:

```bash
git rm "<tracked-agent-file>"
git commit -m "chore: remove tracked agent files"
trama project :link
```

While those tracked files exist, Trama does not overwrite them and warns
`W_TARGET_TRACKED`.

## 10. Activate the agents

An agent has only one mode at a time: `repo` or `project`, never both. The
default is `repo`. Choose one of these two alternatives.

Repo mode (default), PowerShell:

```powershell
trama agent :add "claude"
```

Repo mode (default), bash:

```bash
trama agent :add "claude"
```

Project mode, PowerShell:

```powershell
trama agent :add --mode project "claude"
```

Project mode, bash:

```bash
trama agent :add --mode project "claude"
```

If the agent is already active, `E_AGENT_ACTIVE` names its current mode. To
change it:

PowerShell:

```powershell
trama agent :remove "claude"
trama agent :add --mode project "claude"
```

bash:

```bash
trama agent :remove "claude"
trama agent :add --mode project "claude"
```

## 11. Verify

PowerShell:

```powershell
trama project :status
trama repo :check
trama project :doctor
```

bash:

```bash
trama project :status
trama repo :check
trama project :doctor
```

Finally open your agent inside one of the repositories and confirm that it
loads `AGENTS.md` / `CLAUDE.md`, the commands, the skills and the MCP servers
that belong to that repository.

## Symptom, cause and solution

| Symptom | Cause | Solution |
|---|---|---|
| `E_POINTER_FOREIGN` on `repo :add` | The repository has a pointer to another loom. | Discard it with a normal commit, or relocate with `loom :relocate --from` if it is the same loom with another URL. |
| `W_IMPORT_LINK_SKIPPED` during import | The old folder contains symlinks or junctions. | Import from the real folder and remove the link itself, never its destination. |
| `W_TARGET_TRACKED` when activating agents | The repository already tracks agent files. | Publish the loom, remove the tracked copies in the repository with `git rm` plus a normal commit or pull request, and then run `trama project :link`. |
| `E_AGENT_ACTIVE` on `agent :add` | The agent is already active, in any mode; it can only have one mode at a time. | To change its mode or repositories, run `agent :remove` and add it again with the desired `--mode`; if it already has the mode you want, just use it. |
| Old paths such as `.agents/` keep appearing | Hand-written paths from the previous structure were imported. | Search and correct them during normalization with `/cmd-trama-normalize`. |
| `W_KNOWLEDGE_SKILLS_ALL` in `project :doctor` or after assigning skills | `main` selects `"*"` and other layers exist. | Preview with `trama skill :segregate --dry-run`, then run `trama skill :segregate`; or edit `knowledge/main/knowledge.json` (it may be `[]`). |
| MCP or permission conflicts after importing a v0.0.0 instance | The layer already had a different MCP server or adapter permission; Trama never overwrites it. | Review the proposal under `knowledge/<layer>/context/imported/<source>/mcp/` or `.../adapters/opencode/opencode.json` and merge it by hand if needed. |
