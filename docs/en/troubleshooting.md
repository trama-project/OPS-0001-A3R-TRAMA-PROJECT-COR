# Troubleshooting

- **Changing an agent's mode**: an agent has only one mode at a time, `repo` or
  `project`. `agent :add` on an active agent answers `E_AGENT_ACTIVE` with its
  current mode; remove it with `trama agent :remove <agent>` and add it again
  with `trama agent :add --mode <repo|project> <agent>`.
- **Junctions and Developer Mode**: Trama probes link support once per command.
  If links are not available it falls back to `copy` and warns
  `W_STRATEGY_FALLBACK`; Developer Mode is not required.
- **Claude desktop Worktree (H-51)**: a Worktree session only sees tracked files,
  so materializations under `.claude/` may not appear. Use a normal session or
  the repository's own copy until this is investigated.
- **Paths with spaces**: supported everywhere; generated Claude imports escape
  spaces with `\ `.
- **Git credentials**: Trama never stores credentials. Network commands inherit
  the terminal when stdin is a real terminal; a pipe, a redirected file,
  `< /dev/null` (Linux) or `< NUL` (Windows) is not one, and git runs with
  `GIT_TERMINAL_PROMPT=0`.
- **Choosing SSH or HTTPS when joining**: `project :join` and `repo :fetch`
  accept `--transport ssh|https` for new clones; nothing is remembered and
  without the option each URL is cloned as written. With `--transport ssh`,
  `https://host[:443]/path` becomes `git@host:path`; with `--transport https`,
  `git@host:path`, `ssh://git@host[:22]/path` and `ssh://host[:22]/path` become
  `https://host/path`; host and path stay as written, including `.git`. A URL
  already in the requested transport is used as written without warning. It
  does not convert non-default ports, another SSH user, IPv6 hosts, paths
  starting with `~` (or `/` in `git@host:path`), paths with `%`, `?`, `#` or
  `\`, or other schemes: it clones them as written and warns
  `W_TRANSPORT_UNCHANGED`. Azure DevOps and hosts whose SSH path differs from
  the HTTPS path are not supported. The converted URL only goes to `git clone`
  and its `origin`; `loom.json`, pointers and `state.json` keep the original
  URL, and a later `repo :add` writes this member's loom `origin` URL into the
  pointer, as before. `pushInsteadOf` is safe (with `--transport https` the
  clone uses HTTPS and pushes follow the rule; with `--transport ssh`
  everything uses SSH); `url.insteadOf` rewrites even the chosen form and, like
  SSH host aliases, is not recommended.
- **Behind the remote**: `loom :push` answers `E_LOOM_BEHIND`; run
  `loom :pull` first.
- **Dirty loom**: `loom :pull` answers `E_LOOM_DIRTY`; commit with `loom :push`
  or discard the changes manually. `project :migrate` (also `--dry-run`) only
  asks for a clean loom, and only checks that it is not behind `origin`, when a
  file under `loom/` is pending; with only state, pointers or the global
  configuration pending it migrates them without inspecting the loom.
- **Agent file not updated**: a tracked or unmanaged target is never overwritten
  (`W_TARGET_TRACKED`/`W_TARGET_EXISTS`); a locally edited copy is kept
  (`W_LOCAL_EDIT`). Check `project :doctor`.
- **Damaged MCP file**: an unreadable canonical MCP file or one without a valid
  `format` is skipped with `W_MCP_INVALID` and its relative path; its
  materialization is removed and the command continues. Fix the JSON in
  `loom/knowledge/<layer>/mcp/<name>.json`. `loom :push` refuses a changed MCP
  file it cannot review — invalid JSON, a duplicate key in any object,
  non-object root, unknown top-level field, wrong type in a known field,
  override key not allowed, or `oauth` with an unknown field or wrong type —
  with `E_FORMAT_INVALID` naming the path and
  without showing values, so secrets are not published unchecked; a newer known
  `format` still needs a newer Trama (`E_FORMAT_NEWER`), while a readable
  unknown-family file warns `W_FORMAT_FAMILY_UNKNOWN` and is used and an
  unreadable one stops with `E_FORMAT_NEWER` without counting as damaged (its
  materialization is kept). `project :migrate`
  (also `--dry-run`) warns `W_MCP_ARGS_REF` for a pending definition whose
  `args` contains a `${` that is not `${NAME}`; it does not show the argument or
  block the migration, but fix those arguments before linking.
- **Migration fails after some commits**: `E_MIGRATE_FAILED` tells which
  repositories were committed (`confirmed`) and which pointers were restored
  (`pending`), with the backup path. Run `trama project :migrate` again; if no
  loom file is pending it finishes the remaining pointers without requiring a
  clean loom and leaves the loom as it was. Publish the migrated loom with
  `trama loom :push` when ready. A failed push only warns `W_PUSH_FAILED` with
  the repository name and the migration continues; repeating
  `project :migrate` once up to date retries unpushed pointer migration commits
  (never with `--dry-run`) and warns again if it still fails or is skipped. A
  migration commit already present in a remote reference is not reported again
  (`git log --format=%s HEAD --not --remotes`), even on a branch without
  upstream.
- **Up-to-date migrate reminds to publish the loom**: on an up-to-date run,
  `project :migrate` prints the `trama loom :push` reminder (and `--json` sets
  `loom_unpublished: true`) when a modified versioned loom format file
  (`loom.json`, a knowledge `knowledge.json`, a canonical MCP file or the
  ledger) has a working `format` newer than `HEAD`. After `loom :push` it
  disappears; an unrelated loom change or a modification that does not raise
  the format does not trigger it. A read error counts as false and never stops
  the command.
- **Unknown format family in a project**: a readable file of an unknown family
  (for example `casimir-1`) warns `W_FORMAT_FAMILY_UNKNOWN` once per command and
  family, naming every file, and read-only commands, `project :link` when it
  does not write that file, `project :status` and `project :doctor` continue.
  An unreadable file, any command that would write or delete one of those files,
  `project :migrate` (also `--dry-run`) and `loom :push` stop with
  `E_FORMAT_NEWER` before any effect. `cherenkov-2` still stops every command.
  The global configuration keeps being ignored with its own warning and without
  `W_FORMAT_FAMILY_UNKNOWN`.
- **Commands stop with `E_MIGRATE_PENDING`**: the project has old files. Run
  `trama project :migrate`; `project :doctor` and `project :status` only warn,
  and `loom :pull`, `loom :push` (warns), `project :join`, `help`, `--version`,
  `config` and completion still work. If the message says
  `error.migrate.pending_pull`, run `trama loom :pull`; if the loom is already
  current, ask a teammate to publish it with `trama loom :push` or run
  `project :migrate`. If `project :migrate` answers `error.migrate.pointer_remote`,
  run `git pull` in that repository and repeat.
- **Cherenkov and Trama 1.7.0**: 2.0 writes `"format": "cherenkov-1"` and Trama
  1.7.0 answers "invalid format" (`E_FORMAT_INVALID`) when it reads it. Update
  every member to 2.0 before pulling a migrated loom; there is no migration
  backwards. 2.0 still reads old numeric formats.
- **Global config migration**: `project :migrate` also migrates the config with a
  `config.json.bak`; a damaged, missing or unknown-family config is ignored, and
  a write failure only warns `W_CONFIG_WRITE_FAILED` without undoing the project
  migration. If only the global config (or state, or pointers) is pending, the
  loom may be dirty or behind and the migration still runs. Rerunning
  `project :migrate` on a migrated project says up to date without touching any
  byte or creating a backup.
- **MCP variable missing**: materialization warns `W_MCP_VAR_MISSING` for each
  undefined referenced variable of a server that reaches an active agent
  (`project :link` and every command reusing the MCP plan, text and `--json`,
  without blocking or duplicates) and `project :doctor` still reports its
  finding once. Only presence is checked; the value is never read. Define the
  variable in your environment. An unassigned variable reaches Claude Code as
  the text `${VAR}` and OpenCode as an empty value. On Windows, after creating
  or changing a user variable, reopen the agent; in OpenCode 2.x, stop its
  background service or restart the computer (in the real validation, OpenCode
  did not see the variable until the machine was restarted).
- **Pasting an MCP block**: `mcp :add` never accepts the block as an argument
  (`E_CLI_TOO_MANY_ARGS`). Run it with no block (reads stdin) or use `--file`.
  On a terminal a pasted Markdown fence ends at its closing fence and a pasted
  JSON object ends when the braces close without a trailing comma; finish stdin
  with `Ctrl+D` on Linux or `Ctrl+Z` and Enter on Windows. If several Markdown
  blocks have servers, a terminal asks for the number; without a terminal or
  with `--json`, keep only one. PowerShell 5.1 converts piped text to ASCII, so
  prefer `--file` (it accepts UTF-8 and UTF-16 with BOM) or pasting. After
  `mcp :add`, define the missing variables and run `trama project :link` (or
  `trama agent :add <agent>` if no agent is active). `mcp :remove` without a
  terminal refuses; with `--json` it cancels and deletes nothing. `mcp :show`
  masks secrets with `***`; a damaged file only shows its reason.
- **Revealing MCP values**: `mcp :show --reveal` only works on a real terminal
  and never with `--json`; otherwise it fails with `E_MCP_REVEAL`. In Git
  Bash/mintty standard output is a pipe, so use PowerShell or `cmd.exe`. What
  is revealed stays in the console history; an agent that creates its own
  terminal can request it.
- **Claude Code reads a remote credential as empty**: `mcp :add` warns
  `W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) for `ANTHROPIC_API_KEY`,
  `ANTHROPIC_AUTH_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK`, `HTTPS_PROXY` or
  `NPM_TOKEN` referenced in a remote `url` or `headers`; check that agent's
  behavior for those credentials.
- **OpenCode 1.x option warning**: `W_MCP_OPTION_UNSUPPORTED` (`name`,
  `option`) appears only with an active OpenCode 1.x agent. `oauth.authServerMetadataUrl`
  is omitted in V1; an `opencode.timeout` object is reduced to `catalog`, or
  `startup`, or `execution`. Update OpenCode to 2.x or remove the option if
  needed.
- **MCP import warnings**: `W_IMPORT_MCP_DEFAULT` means an imported
  `${NAME:-default}` was saved as `${NAME}` and the default was discarded;
  `W_IMPORT_MCP_FIELD` lists dropped or omitted field names (never values),
  including `oauth` when a Claude `oauth` block is dropped (except an empty
  `{}`); `W_IMPORT_MCP_SKIPPED` means the server uses an unsupported feature and was
  omitted (for `cwd`, put the full path in `args` or use a variable). No warning
  contains a value.
- **Unsupported MCP features in the loom**: SSE, WebSocket, `cwd`, `envFile`,
  `inputs` and `headersHelper` are not supported; `knowledge :import` omits
  such servers with `W_IMPORT_MCP_SKIPPED`, and `${input:…}` is rejected the
  same way. References do not accept `${NAME:-default}`. Also keep references
  exact (`${NAME}` in `env`, `Bearer ${NAME}` or `${NAME}` in `headers`,
  `${NAME}` anywhere in `args` and `url`).
- **Special characters in a variable**: values containing `$`, `{`, `}` or `%`
  have not been ruled out as failing in OpenCode's `{env:}` substitution. Use
  alphanumeric passwords for the variables a `{env:NAME}` reference expands.
  `project :doctor` reports `W_MCP_VAR_CHARS` for servers that reach OpenCode;
  the value is examined in memory and never printed, stored or logged.
- **MCP `os` filter**: a definition with `os` that does not include this system
  is not materialized (it is not an error); `mcp :list` shows the column.
- **`${TRAMA_LOOM}`**: it is only valid in `command` and `args`; in `env`,
  `headers` or `url` the definition is invalid (`W_MCP_INVALID`).
- **Adapter permissions**: only `permission` in
  `knowledge/main/adapters/opencode/opencode.json` and `permissions` in
  `knowledge/main/adapters/claude/settings.json` are read; any other key is
  ignored with `W_ADAPTER_KEY_IGNORED`. An invalid adapter JSON is ignored with
  `W_ADAPTER_INVALID` and never merged.
- **JSONC import**: `opencode.jsonc` is normalized before import; an invalid one
  is skipped with `W_IMPORT_JSONC_INVALID` and not copied.
- **Relocation**: `loom :relocate` rewrites the pointers of repos that point to
  the old URL and creates a missing one like `repo :add`; it answers
  `E_POINTER_FOREIGN` only for a pointer that is neither the old nor the new URL.
  Repos without a clone are reported with `W_RELOCATE_MISSING_CLONE`; run
  `repo :fetch` and repeat. `E_REPO_BUSY` means the repo is in the middle of an
  operation. `--dry-run` writes nothing. If the origin is already the new URL but
  the pointers still have the old one (for example after `project :join` with the
  new URL), pass `--from "<old-url>"`. If the command is interrupted, run it again
  with the same new URL: the pending mark in `.trama/state.json` resumes it.
  After either relocate command, publish the loom with `loom :push`.
- **Imported knowledge and `/cmd-trama-normalize`**: `knowledge :imports` lists
  the pending ledger entries; `knowledge :settle` marks them settled. The builtin
  command only works on those entries and on `context/imported/`. If it is
  missing, check `project :builtins` (it may be disabled on this machine or
  overridden by a loom file).
- **The agent can read the environment**: when an MCP failed, OpenCode used
  `psql` with the database password from its own environment. Prefer
  `permission bash: ask` and a read-only database user per MCP.
- **`npx` MCP does not start on Windows**: the Claude driver wraps commands that
  resolve to `.cmd`/`.bat` as `cmd /c`; the OpenCode driver does not (2.4.x
  launches `npx` directly). The canonical file never contains the wrapper.
- **Remote MCP headers and URL**: variable expansion in `headers` is not
  verified in the desktop app (P-15); prefer `env` for local servers and check
  the agent's own logs. Claude Code reads some credential variables in remote
  `url`/`headers` as empty in some cases. A loom can request any environment
  variable of the member in a remote `url` or `headers`; review the loom before
  trusting it.
- **Installer version and format pins**: `TRAMA_VERSION` accepts `N.N.N` or
  `vN.N.N` with an optional suffix; `TRAMA_FAMILY` is `cherenkov` or `legacy`;
  `TRAMA_FORMATS` is a comma-separated list of `type=version` pins for `loom`,
  `knowledge`, `mcp`, `pointer`, `state`, `ledger` and `config`. Invalid shapes
  stop before downloading. With `TRAMA_FAMILY` or `TRAMA_FORMATS`, the installer
  picks the newest matching release from its release table and prints the
  version and formats it writes; with `TRAMA_VERSION` too, that version must be
  in the table and satisfy the pins. When nothing matches, the installer repeats
  what was requested and says that nothing was installed or changed. See
  [Getting started](getting-started.md#2-install-trama).
- **Installer download failure**: the message names the Trama version being
  installed and says that nothing was installed or changed; check the version
  string, the network or `TRAMA_DOWNLOAD_BASE`.
- **Command not found after install**: on Linux, the default folder
  `~/.local/bin` gets a `# >>> trama path >>>` block in the shell profile when it
  is not in `PATH`; run the printed `source <profile> && which trama && trama --help`
  or open a new shell. With `TRAMA_INSTALL_DIR` the profile is not edited: run
  the printed `echo 'export PATH="<dir>:$PATH"' >> ...` command (or
  `fish_add_path`). On Windows, open a new terminal after the default folder is
  added to the user PATH; with `TRAMA_INSTALL_DIR`, run the printed PowerShell
  5.1 command and open a new terminal. `--uninstall` keeps the Linux PATH block
  because `~/.local/bin` may be shared with other programs.

Use `trama --json project :doctor` when reporting a problem.
