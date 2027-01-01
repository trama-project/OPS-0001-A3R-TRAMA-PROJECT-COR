# Upgrading to Trama 2.0

Trama 2.0 writes a new format in every Trama file: `"format": "cherenkov-1"`
(a family plus a version). The seven file types are `loom.json`,
`knowledge.json` of every knowledge layer, canonical MCP files, repository
pointers (`.trama-loomref.json`), `state.json`, the import ledger
(`knowledge/main/context/imported/ledger.json`) and the global configuration
(`config.json`).

Trama 1.x does not understand this format: it answers "invalid format"
(`E_FORMAT_INVALID`) and changes nothing. Update the whole team before anyone
pulls a migrated loom, because the pointers are committed in every code
repository.

## Before you start

- Finish and publish pending work in the loom (`trama loom :push`) and in each
  code repository (`git status`, then commit and push). When a file under
  `loom/` is pending, `project :migrate` requires a clean loom that is not
  behind `origin`; with only state, pointers or the global configuration
  pending it migrates them without inspecting the loom. Before migrating, every
  repository listed in `loom.json` must have its clone under `repos/`: check
  with `trama repo :list` and clone the missing ones with `trama repo :fetch`
  while still on 1.7.0 (Trama 2.0 or later blocks `repo :fetch` while a migration
  is pending). For each repository whose pointer will be migrated, the preflight
  requires a git identity (`user.name`, `user.email`) and no operation in
  progress (merge, rebase, cherry-pick, revert, bisect or detached `HEAD`), not
  an empty `git status`.
- Agree on **one migrator per project**. That person runs the migration and
  publishes the result; the rest of the team waits for the migrated loom and
  pointers before pulling them.
- Each project (its own `loom/` and `repos/`) is migrated separately. The same
  machine can migrate several projects, one after another, with the same
  commands.

## If you are the migrator

### 1. Install 2.0.0 or later

On Linux (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
trama --version
```

On Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
trama --version
```

Open a new terminal (or run the `source` command the installer prints) if
`trama` is not found yet.

### 2. Inspect the project

From the project root (the folder that contains `loom/` and `repos/`):

```bash
trama loom :pull
trama project :doctor
trama project :migrate --dry-run
```

- `loom :pull` brings any pending loom changes and re-materializes the agents.
  It needs a clean loom.
- `project :doctor` lists pending migrations (`migration.pending`) without
  changing anything. `project :status` also reports them.
- `project :migrate --dry-run` prints the plan and any `W_MCP_ARGS_REF` warning
  without writing, backing up or using the network. It still requires a clean
  loom when a file under `loom/` is pending.

### 3. Migrate

```bash
trama project :migrate
```

What the command does:

- Checks every pending pointer before writing anything (ownership, links, no
  operation in progress, git identity). On the real run, when a loom file is
  pending, it also asks `origin` about the loom, and it asks each pending
  repository's upstream and stops with `error.migrate.pointer_remote` if a
  repository pointer is already migrated on its upstream; `--dry-run` never
  uses the network.
- Copies the project files to `.trama/backup/<YYYYMMDD-HHMMSS>/` (state,
  `loom.json`, every `knowledge.json`, MCP files, ledger and pointers) with a
  `manifest.json` mapping each backup copy to its project-relative source. Trama
  keeps the five most recent backups it created in `.trama/backup/`.
- Rewrites pending files to `cherenkov-1`: `loom.json` and MCP files go
  `-1 → -2 → cherenkov-1`; knowledge descriptors, pointers, `state.json`, the
  ledger and the global configuration go `-1 → cherenkov-1`. The `-1 → -2` step
  of 1.0 manifests and 1.2 MCP files rewrites the whole document: key order and
  the escaping of `&` may change, with the same content. The Cherenkov step
  changes only the top-level `format` value; other bytes (key order,
  indentation, final newline) are preserved.
- Migrates the global configuration too, outside the project backup: it copies
  `config.json` to `config.json.bak` next to it (`%APPDATA%\trama\config.json`
  on Windows, `${XDG_CONFIG_HOME:-~/.config}/trama/config.json` on Linux) and
  rewrites it in `cherenkov-1`. A missing, damaged or unknown-family
  configuration is ignored.
- Commits each migrated repository pointer with a scoped commit
  (`chore(trama): migrate loom pointer`) and pushes it when the repository has
  an upstream and every unpushed commit is Trama-generated. A push that cannot
  happen warns `W_PUSH_SKIPPED`; a failed push warns `W_PUSH_FAILED` with the
  repository name and the command continues, exiting 0. Repeating
  `project :migrate`, even after the project is up to date, retries these
  pointer commits while it is not `--dry-run`; a migration commit already
  present in a remote reference is not warned about again, even on a branch
  without upstream.
- Re-materializes every active agent from the migrated loom.

What the command does **not** do:

- It does not commit or push the loom. The migrated `loom/` files remain as
  local changes until you publish them with `trama loom :push`.
- It does not commit or push other changes in the code repositories, and it does
  not push a pointer when the repository has no upstream or has unpushed commits
  not made by Trama (`W_PUSH_SKIPPED`). Those commits stay local for you to push
  with your usual git workflow.
- It does not publish releases or tags.
- It does not migrate anything backwards.

### 4. Publish what the command did not publish

Publish the loom:

```bash
trama loom :push
```

If the migration warned `W_PUSH_FAILED` or `W_PUSH_SKIPPED` for a repository,
the pointer commit is kept locally; push it from that clone:

```bash
git -C repos/<repo> push
```

Once nothing is pending, `trama project :migrate` reports the project is up to
date and reminds you to publish the loom if its versioned format files are
still modified above `HEAD` (a change that does not raise their `format` does
not count). The up-to-date run also retries any unpushed pointer migration
commit; if it still warns `W_PUSH_FAILED` or `W_PUSH_SKIPPED`, push it from that
clone. `--dry-run` never pushes.

### 5. Verify

```bash
trama project :doctor
trama project :status
trama repo :check
```

There should be no pending migration, the loom should be clean after
`loom :push`, and `repo :check` should report `ok` for every repository. If you
need to rebuild agent files, run `trama project :link`.

## If you are on the rest of the team

Do this only after the migrator has published the loom and the migrated
pointers. Install 2.0.0 or later first (the same commands as above): Trama 1.x cannot
read `cherenkov-1`.

From the project root:

```bash
trama loom :pull
git -C repos/<repo> pull
```

Repeat `git -C repos/<repo> pull` for every repository (use `trama repo :list`
to see the repository names). Then check:

```bash
trama project :doctor
trama project :status
```

`loom :pull` works even if your local loom was still on an old format; it
validates the remote formats, fast-forwards and re-materializes the agents. If
a command answers `error.migrate.pending_pull`, run `trama loom :pull`; if the
loom is already current, ask the migrator to publish it with `trama loom :push`
or run `trama project :migrate`. If `project :migrate` answers
`error.migrate.pointer_remote`, run `git pull` in that repository and repeat.

## Several projects on one machine

Each project has its own loom, repositories, `state.json` and
`.trama/backup/`; repeat the migrator steps in each project separately, and
coordinate each team independently.

The global configuration is shared by the user account (not by project) and
only stores the interface language. The first `project :migrate` that finds it
pending migrates it and writes `config.json.bak` next to it; it is not inside
any project backup and is not versioned. Later projects find it up to date.
`trama config :lang` also writes `cherenkov-1`; when a configuration already exists, its previous content stays in `config.json.bak`.

## Problems

- **Failed or skipped push**: `W_PUSH_FAILED` names the repository; the commit is
  kept and the migration exits 0. `W_PUSH_SKIPPED` means the repository has no
  upstream or has unpushed commits not marked `Trama-Generated: true`. Rerunning
  `project :migrate` once up to date retries the push (unless `--dry-run`) and
  warns again if it still fails or is skipped; a migration commit already in a
  remote reference is not reported again. Otherwise push the pointer commit
  yourself with `git -C repos/<repo> push` (after setting an upstream if
  needed), then check with `trama repo :check`.
- **A repository was not cloned during the migration**: `project :migrate`
  only inspects the pointers of repositories cloned under `repos/`, so a
  missing clone keeps its old pointer and the team gets `E_MIGRATE_PENDING`.
  After `trama loom :push`, run `trama repo :fetch` and then
  `trama project :migrate` again.
- **Dirty loom**: `E_LOOM_DIRTY` comes from `loom :pull` and from
  `project :migrate` (also in `--dry-run`) when a file under `loom/` is
  pending. With only state, pointers or the global configuration pending, or
  with nothing pending, `project :migrate` does not inspect the loom. Publish
  the pending loom changes with `trama loom :push` (it warns about pending
  migrations but does not block the push) or discard them by hand, then repeat.
  If the loom is behind `origin`, `loom :pull` first; with nothing pending,
  `project :migrate` also does not check whether the loom is behind.
- **`W_MCP_ARGS_REF`**: a pending MCP definition has an `args` value with a
  `${` that does not open a `${NAME}` reference. The warning names the server
  and its relative path, never the argument, and does not block the migration;
  the migrated definition may be invalid until you fix its `args`. Edit
  `loom/knowledge/<layer>/mcp/<name>.json`, then run `trama project :link`.
  `project :doctor` and `mcp :show` report an invalid definition with its reason.
- **Damaged MCP file**: invalid JSON or an unreadable/missing `format` is
  skipped with `W_MCP_INVALID` and its relative path; the command continues and
  removes its old materialization. `loom :push` refuses to commit a changed MCP
  file it cannot review with `E_FORMAT_INVALID` naming the path (and commits
  nothing). Fix the JSON in `loom/knowledge/<layer>/mcp/<name>.json`. A newer
  format (`cherenkov-2`) stops with `E_FORMAT_NEWER`; a readable unknown-family
  file warns `W_FORMAT_FAMILY_UNKNOWN` and is used, while an unreadable one stops
  with `E_FORMAT_NEWER` without counting as damaged (its materialization stays).
- **Unknown format family in a project**: a readable file (for example
  `casimir-1`) warns `W_FORMAT_FAMILY_UNKNOWN` once per family and is used by
  read-only commands, including `project :link` when it does not write that
  file; `project :status` and `:doctor` exit 0. An unreadable file, any command
  that would write or delete it, `project :migrate` (also `--dry-run`) and
  `loom :push` stop with `E_FORMAT_NEWER` before any effect. `cherenkov-2` still
  stops every command, and an unknown-family global configuration is still
  ignored with its own warning.
- **SSE, WebSocket or `cwd`**: the canonical loom format supports local stdio
  and Streamable HTTP remotes only; SSE/WebSocket, `cwd`, `envFile`, `inputs`,
  `headersHelper` and `${input:…}` are not supported. `knowledge :import` omits
  such servers with `W_IMPORT_MCP_SKIPPED`; `mcp :add` rejects them naming the
  field. For `cwd`, use a full path in `args`, or a `${NAME}` reference if the
  path differs between people.
- **Undefined variables**: materialization warns `W_MCP_VAR_MISSING` (`name`,
  `var`) for each referenced variable that is not present in your environment;
  it checks presence only and does not block. `project :doctor` also reports it.
  Define the variable in your environment (or OS user variables; then reopen
  the agent, and in OpenCode 2.x stop its background service or restart the
  computer). An unassigned variable reaches Claude Code as the literal text
  `${VAR}` and OpenCode as an empty value. With OpenCode 1.x,
  `W_MCP_OPTION_UNSUPPORTED` notes omitted options; `project :doctor` warns
  `W_MCP_VAR_CHARS` for values OpenCode may not expand.
- **Agent files**: `project :migrate` re-materializes every active agent and
  rebuilds generated command, subagent and builtin copies. It never overwrites
  a tracked or unmanaged target (`W_TARGET_TRACKED`, `W_TARGET_EXISTS`) and
  keeps locally edited copied/reference files (`W_LOCAL_EDIT`). A tracked
  `.mcp.json` or `opencode.json` in a repository is not overwritten; import it
  or remove it from the repository if you want the loom's servers there. If
  `project :doctor` reports `materialization.stale`, run `trama project :link`.
  A local MCP server is not materialized until you trust it
  (`W_MCP_UNTRUSTED`); remote servers do not ask for trust.

## There is no backward migration

Trama 2.0 only migrates forward. Once files are `cherenkov-1`, Trama 1.7.0
cannot read them and answers `E_FORMAT_INVALID`; do not run the migration until
the whole team has 2.0.0 or later.

### Stay on 1.7.0 with `TRAMA_VERSION` before migrating

To keep using 1.7.0 until the team migrates, pin the installed release when
running the installer.

On Linux (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | TRAMA_VERSION=1.7.0 sh
trama --version
```

On Windows (PowerShell):

```powershell
$env:TRAMA_VERSION = "1.7.0"
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
Remove-Item Env:TRAMA_VERSION
trama --version
```

### What can be restored and how

Trama has no command to restore a migration backup; the backups are plain
copies. Before migrating, `project :migrate` keeps copies in
`.trama/backup/<YYYYMMDD-HHMMSS>/` with a `manifest.json` whose `files` list
each `source` (project-relative path) and `backup` (path inside the backup
folder). To restore manually, copy each backup file back to its `source` path:
`state.json` to `.trama/state.json`, `loom.json` and the knowledge/ledger/MCP
files back under `loom/`, and `pointers/<repo>.json` to
`repos/<repo>/.trama-loomref.json`. The global configuration is restored from
`config.json.bak` next to `config.json` (it is not inside the project backup).
If a migrated pointer or loom commit was already pushed, restoring the local
files does not remove those commits from the remote history; reverting them
requires git work in each repository and the loom, coordinated with the team.
Trama 2.0 can still read old numeric formats, but it blocks commands with
`E_MIGRATE_PENDING` until the project is migrated again.
