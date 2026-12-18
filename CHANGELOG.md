# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.7.0] - 2026-12-18

Imports legacy v0.0.0 adapters into the target layer and adds a command to
segregate skills when `main` selects every skill.

### Added

- `skill :segregate [--dry-run]` replaces `"*"` in `knowledge/main` with the
  pool skills no layer selects explicitly (alphabetical, may be `[]`),
  re-materializes and reports the new `main` list and the skills each repository
  stops receiving. With `--json` it returns `knowledge`, `skills`,
  `changed` and `removedByRepo` (arrays are always `[]`, never `null`). An
  explicit `main` or a loom without extra layers is left unchanged; a layer
  with `"*"` warns `W_KNOWLEDGE_LAYER_SKILLS_ALL`. It requires format 2.
- `knowledge :import` of a v0.0.0 `--from path` source reads MCP servers from
  `adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` and
  `adapters/claude/.mcp.json` after the root files, with the same link, size and
  secret filters. The legacy `adapters/opencode/opencode.json` writes
  `permission` to `knowledge/<layer>/adapters/opencode/opencode.json` with the
  rule order preserved and warns `W_IMPORT_PERMISSIONS`; other keys (without
  `mcp`, `permission` or `$schema`) go to `context/imported/` with
  `W_IMPORT_LEGACY_ADAPTER` and its key names.
- `W_KNOWLEDGE_SKILLS_ALL` is also emitted once when assigning skills to
  another layer (`knowledge :import --into`, `skill :add --knowledge`,
  `skill :enable --knowledge`, `knowledge :assign`) while `main` has `"*"`. The
  message, also in doctor, ends with `trama skill :segregate --dry-run`.

### Fixed

- Duplicate MCP servers in one import are compared in canonical form: identical
  definitions are written once, and different definitions with the same name
  become conflicts under `context/imported/<source>/mcp/<name>.json` (then
  `-2`, `-3`…). With `--into` a layer, a server identical to `main` is skipped;
  a different one is copied to the layer.
- Any unreadable `opencode.json`, at the root or in an adapter, is omitted and
  never copied, with `W_MCP_INVALID` and its full path in `name`, for
  `--from repo`, `--from path` and `--as documents|tools`. Literal MCP values
  never reach the loom.
- `cmd-trama-normalize` notes that adapter permissions and MCP already arrive
  in the layer; only conflicts remain.

## [1.6.2] - 2026-12-18

Fixes README files loaded as agent instructions and JSON output of empty lists,
and adds a guide for adopting existing projects.

### Fixed

- `README.md` (in any letter case) in `adapters/<agent>/` is documentation and
  is no longer loaded as agent instructions in any layer or driver. Other `.md`
  files are unchanged, and an exposed `README.md` under `documents/` is still
  loaded because it was requested explicitly. **If a loom keeps agent
  instructions in `adapters/<agent>/README.md`, rename that file** (for example
  to `instructions.md`); otherwise it stops being loaded after upgrading.
- `E_AGENT_ACTIVE` now reports the agent's current mode (`agent` and `mode`
  parameters) and includes the commands to remove and re-add it in the other
  mode. `agent :add` still does not change modes by itself and exit code 1 is
  unchanged; long help for `agent :add` explains the one-mode rule.
- With `--json`, empty lists are emitted as `[]` instead of `null`, including
  nested lists (`mcp :list` `os` and `knowledge :import` `plan` are always
  present), and `warnings` is always present as `[]` on successes, execution
  errors and usage errors; errors still omit `data`. The `repos` field of an
  agent is still omitted when it covers every repository.
- With `--json`, `knowledge :import --into <layer>` and `skill :add --knowledge
  <layer>` now write to that layer instead of silently using `main`; without
  the modifier they keep using `main`.

### Added

- New guide `adopting-existing-projects.md` (English and Spanish) with a
  pre-flight checklist, old pointers, project and repository creation, layers,
  importing, MCP and skills caveats, normalization, publishing and cleanup,
  agent modes, verification and a symptom/cause/solution table. Linked from the
  READMEs, getting started and import and migration pages. Documentation
  updated for `E_AGENT_ACTIVE`, changing an agent's mode, `README.md` in
  adapters, JSON empty lists and `cleanup_commit`.

## [1.6.1] - 2026-12-18

Fixes the misplaced global `--json` flag in examples and lets boolean modifiers
take their value as a separate token.

### Fixed

- `--json` is a global flag and goes before the subject. Help examples
  (`help_en.go`, `help_es.go`), `cmd-trama-normalize`, troubleshooting docs and
  the bug report issue template now put `--json` before the subject; help
  examples also put modifiers before the positional argument. Tests parse all
  help examples against the grammar and reject global flags after the subject
  in builtins, docs, READMEs and issue templates.
- Boolean modifiers accept three forms: `--flag`, `--flag=true|false` and
  `--flag true|false`. The next token is consumed only when it is exactly
  `true` or `false`; any other token keeps its previous meaning. A positional
  argument literally named `true` or `false` right after a bare boolean can be
  passed as `--flag -- true` or `--flag=true true`. Help shows
  `--flag [true|false]`; completion offers `true`/`false` after a bare boolean
  and does not count them as the positional argument.

## [1.6.0] - 2026-12-18

Installers can enable tab completion with consent (ADR0004 [V2], SPEC 0.9.0).

### Added

- `install.ps1` and `install.sh` ask `Enable tab completion for <shell>? It
  adds a marked block to <file>. [y/N]` before downloading. Enter keeps the
  current state (`[Y/n]` when the block exists); an explicit no removes Trama's
  block and continues. `TRAMA_COMPLETION=yes|no|ask` selects the mode; with
  `ask` and no terminal or with `CI` defined the profile is untouched and the
  installer prints how to enable completion. `TRAMA_VERSION` older than 1.5.0
  does not offer completion; 1.5.0/1.5.1 warn about known Tab bugs.
- The block sits between `# >>> trama completion >>>` and
  `# <<< trama completion <<<`, is ASCII, calls the installed binary by its
  quoted absolute path only when it exists, and requests the script from Trama
  at each shell start. Reinstalling replaces it without duplicating; an
  incomplete marker pair, an active manual `trama config :completion` line or a
  pasted script produce warnings without deleting user content. Uninstall
  removes only the block (or fish's own file).
- Safe profile writes preserve bytes outside the block, encoding (UTF-8 with or
  without BOM, UTF-16), line endings, permissions and symlinks, with a temporary
  backup restored on failure.
- Windows: the installer configures the running PowerShell 5.1/7 and the other
  engine if installed; each is queried with `-NoProfile -NonInteractive` and a
  cleared `PSModulePath`. It stops before downloading for restricted policies
  (`Process` ignored), group policy or restricted language mode, UNC profiles,
  downloaded profiles under `RemoteSigned`, and read-only/unwritable profiles
  or folders, with the four-part message and exact command when one exists.
- Linux: the shell comes from `$SHELL` (fallback `getent passwd`); bash edits
  `~/.bashrc`, zsh uses `ZDOTDIR` and loads `compinit -i` only without
  `compdef`, fish uses `conf.d/trama.fish` and leaves foreign files untouched.
  It stops before downloading for sudo, foreign-owned or unwritable files or
  folders, immutable/managed/read-only profiles and noexec install directories.
  With an unsupported shell it warns and installs without completion. It also
  warns when bash login files do not source `~/.bashrc`.
- Tests (`internal/installer`): Windows PowerShell 5.1/7 harness and policy
  rows; Linux bash/zsh/fish, dash, pty prompts through `curl | sh`, byte-exact
  profile checks, encodings and symlinks, every blocking row with unchanged
  files, and end-to-end new-shell completion (`:pull`, `:push`, `:relocate`).
  CI installs zsh, fish and shellcheck on Ubuntu and runs `shellcheck
  install.sh`.

### Fixed

- Windows: `install.ps1` computes the download's SHA-256 with .NET
  (`SHA256.Create()` over a `FileStream`, disposing both in `finally`) instead
  of the `Get-FileHash` function. Windows PowerShell 5.1 launched through an
  intermediate process can inherit PowerShell 7's `PSModulePath`, which shadows
  `Microsoft.PowerShell.Utility` and makes `Get-FileHash` disappear; a hashing
  failure now stops the install without skipping verification, and the process
  `PSModulePath` is never modified. Regression tests run 5.1 with a simulated
  PowerShell 7 module first in `PSModulePath` for correct install, bad checksum
  and uninstall, keep the inherited path in all tests, and verify profile-block
  and `config :completion powershell` completion in the same situation.
- Windows: removing the block from a profile that only contained it leaves an
  existing empty file instead of failing with a null byte array; existing
  0-byte profiles and all four encodings are handled on reject and uninstall.
- Windows: `. { irm … | iex }` runs the installer again; test harnesses use an
  explicit `TRAMA_TEST_LOAD_ONLY` signal instead of the invocation name.
- Windows: asking once when 5.1 and 7 are installed, naming both profile files;
  query or profile-path failures only stop when completion was accepted and
  otherwise warn and continue.
- Windows: the current executable is taken from `$PSHOME` first, with the
  process only as fallback, and engine-kind checks compare with parentheses.
- Both installers: a failed write keeps the backup, reports its path and never
  claims restoration when restore also failed; `install.sh` refuses to write
  when the previous copy cannot be made.
- Linux: an existing `rc` file only checks the file (owner, write permission and
  read-only filesystem), not an unwritable parent folder; NixOS no longer blocks
  editable profiles; `ZDOTDIR` is queried with `zsh -c` (covering `~/.zshenv`);
  the `noexec` suggestion uses a different example folder and a self-contained
  `curl … | sh` command mentioning execution and `PATH`.
- Block messages are split into the four parts on separate lines, with the
  exact command alone on its own line.

### Docs

- `README.md`, `README.es.md`, `docs/en|es/getting-started.md` and
  `docs/en|es/completion.md` describe installer activation, non-interactive
  modes and blocking checks. SPEC 0.9.0 (§6.7, §14, M16) and ADR0004 [V2] and
  [V3].

## [1.5.2] - unreleased

Fixes tab completion in PowerShell 5.1/7, bash, zsh and fish.

### Fixed

- PowerShell: `:none` no longer discards all suggestions, and the empty current
  word is preserved when Windows PowerShell 5.1 (or Legacy native argument
  passing) drops empty arguments, so `trama loom ` suggests actions and
  `trama loom :pu` suggests matching actions.
- bash: logical words are rebuilt from the line up to the cursor so `:` word
  breaks (`loom :pu`) reach `__complete` intact, and the prefix already present
  after `:` is trimmed from `COMPREPLY`; works without `bash-completion`. When
  the current `COMP_WORDS` entry is only `:`, `COMPREPLY` carries the suffix
  (`pull`, `push`, `relocate`) filtered with an empty prefix, so readline no
  longer inserts a second `:` (`trama loom ::`).
- zsh: each word is passed separately to `__complete`, and `:` in suggested
  values is escaped for `_describe`.
- fish: `:none` no longer returns early and hides the suggestion lines.

### Tests

- New behavior tests load each embedded script in its shell (PowerShell via
  `TabExpansion2` with a temporary compiled binary; bash, zsh and fish through
  their completion machinery) and skip a shell that is not installed or is on
  `PATH` but cannot run a trivial command (for example `bash.exe` from Windows
  without a WSL distribution); a failing completion script still fails. Cases:
  `trama `, `trama lo`, `trama loom `, `trama loom :pu`, `trama loom :`,
  `trama loom :push `, `trama loom :push --m`, `trama config :completion `,
  `trama --lang ` and `trama skill :add --path `. In bash the `trama loom :`
  case uses `COMP_WORDS = trama loom ':'` and expects `pull push relocate`. The
  fish test wrapper passes `$argv` unquoted so arguments stay separate. The
  tests failed with the 1.5.1 scripts (and the `trama loom :` case failed with
  the first bash fix) and pass with the fixed ones in Windows PowerShell 5.1
  and bash.

### Docs

- `docs/en|es/completion.md`: installing Trama does not enable completion, how
  to create the profile folder when missing, and remaining Windows PowerShell
  5.1 limits. SPEC 0.8.2 clarifies that `:none` means no path delegation.

## [1.5.1] - 2026-12-18

One 100 MB per-file limit shared by import and `loom :push`.

### Changed

- `knowledge :import` now skips files over 100 MB instead of 1 MiB
  (`W_IMPORT_TOO_LARGE`); the limit is the single constant `MaxFileSize`
  (100 MiB, GitHub's hard per-file limit).

### Added

- `loom :push` checks the size with `os.Lstat` (never following links) of every
  changed or new loom file before `git add -A`. A file over 100 MB aborts
  without committing with `E_LOOM_FILE_TOO_LARGE` (exit 1, `{files}`; also in
  `--json`) and suggests removing it from the loom or using Git LFS on your
  own. Deleted files do not count.

### Docs

- SPEC 0.8.1 (§6.2 `loom :push`, §10 import, error and warning tables, M15),
  `docs/en|es/{commands,errors,import-and-migration,team-workflow}.md`, this
  section.

## [1.5.0] - 2026-12-18

Tab completion and detailed CLI help (ADR0004).

### Added

- Tab completion for PowerShell 5.1/7, bash, zsh and fish. `trama config
  :completion <shell>` prints the embedded registration script on stdout; Trama
  never edits profiles or runs a shell. The script calls the hidden `trama
  __complete <words…>` subcommand, which answers from `grammar.Commands` and the
  local project state (repos, skills, knowledge layers, agents, MCP servers,
  builtins, languages) and delegates paths to the shell's native completion.
  It never writes, uses the network, runs git or MCP servers, or reads
  environment variable values; outside a project or with damaged state it falls
  back to static suggestions without messages and always exits 0.
- Value kinds (`free`, `dir`, `path`, `url`, `repo`, `skill`, `knowledge`,
  `agent`, `mcp`, `builtin`, `lang`, `topic`) on every grammar argument and
  modifier so completion knows what to offer.
- `help` subject with topics: `trama help` lists them and `trama help :layers`,
  `:mcp`, `:completion`, `:modes` show short guides that point to
  `docs/{en,es}/`.
- Detailed help: action help shows the long description, argument, every
  modifier with its explanation, allowed values and default, at least two
  examples and related commands; subject help adds one line per action and a
  typical example.
- Help aliases accepted in all help positions: `-help`, `--h`, `--?`, `-h`,
  `-?`, `/h`, `/?` (never suggested or shown in help/messages).
- `E_CLI_HELP_TRAILING` (exit 2): any token after `--help` or an alias fails
  with the correct form as `{suggestion}`.
- Similarity suggestions (Levenshtein ≤ 2) for unknown subjects and actions;
  help-flag typos (`--hlep`, `/help`, `-H`, `--ayuda`, …) fail with
  `E_CLI_UNKNOWN_FLAG` suggesting `--help`.
- `docs/en|es/completion.md` (how to load the script in each shell and the
  bash/zsh `-?`/`/?` globbing warning).

### Changed

- Help, messages and completion suggest only `--help`; subject and action are
  validated before help.

### Docs

- SPEC 0.8.0 (help aliases and errors, detailed help, `help` subject, §5.3 tab
  completion, §6.7 `config :completion`, error table and M14),
  `docs/en|es/{commands,errors,completion}.md`, this section.

## [1.4.0] - 2026-12-17

Portable loom paths in commands, rebuilt generated copies and a generic ADR builtin.

### Added

- `{{loom-absolute-path}}` marker in commands, subagents and builtins (all
  layers, adapter overrides and embedded commands): at materialization Trama
  replaces it with the absolute path of the local `loom/` checkout using `/`
  separators. A file without the marker is materialized as before. Repo mode and
  project mode receive the same absolute path.
- New embedded command `cmd-create-new-adr`, generic for any loom, with
  `{{loom-absolute-path}}` in all its paths and `{{ask-tool}}` in its body
  (rendered as `AskUserQuestion` for Claude Code and `question` for OpenCode).
  It looks for the loom's ADR standard, asks with the agent's question tool
  when none exists (format: Nygard, MADR, Y-statement or other; numbering and
  index), then asks missing context, drafts the ADR in
  `knowledge/main/context/decisions/` (next free `ADR####` or an amendment),
  requests approval and updates the index. It never invents a standard.
- `project :doctor` finding `materialization.stale` with the copy path; it
  suggests running `project :link`.

### Changed

- `project :link` (and `agent :add`, `knowledge :assign/:new/:remove`,
  `knowledge :import`, `project :migrate`, `loom :pull`) deletes and rebuilds
  generated command, subagent and builtin copies even when the hash matches or
  the file was edited by hand; git-tracked targets are still never overwritten,
  and copied skills/references keep the local-edit rule.
- `cmd-trama-normalize` (version 1.4.0) uses `{{loom-absolute-path}}` in its
  paths instead of loom-relative routes. Both builtins are 1.4.0.

### Removed

- From Trama's own loom: `knowledge/main/commands/cmd-analyze-project.md` and
  `knowledge/main/commands/cmd-create-new-adr.md` (the latter would override
  the new builtin).

### Docs

- SPEC 0.7.0 (materialization, canonical marker and builtins, doctor),
  `docs/en|es/skills-and-commands.md` (marker, ADR builtin, rebuilt copies),
  `docs/en|es/commands.md`, this section.

## [1.3.2] - 2026-12-16

Fix for the migration dead end of `loom :push`.

### Fixed

- `loom :push` no longer refuses with `E_MIGRATE_PENDING` when the project has
  pending migrations. It prints them as a warning (text and `--json`,
  `W_MIGRATE_PENDING`) and commits and pushes anyway, because pushing is what
  leaves the loom clean so `project :migrate` can run. A local file newer than
  this binary is still refused with `E_FORMAT_NEWER`.
- `project :migrate` still requires a clean loom (it never mixes user changes
  with the migration). `loom :pull` was already exempt from pending migrations.

### Notes

- v1.3.0 was tagged but never published (its CI failed); its content shipped in
  1.3.1.

## [1.3.1] - 2026-12-16

Knowledge layers: `main` is the base and every repository may add one layer.

### Added

- Knowledge layers: `repos[].knowledge` may name any layer under
  `knowledge/<k>/`. `main` always applies and the layer is added for its
  repositories: instructions (AGENTS.md and adapters of both), commands,
  subagents and MCP are the union with the layer winning name clashes; skills
  and `expose` are the union; adapter permissions are merged by key.
- `knowledge :new "<k>"`, `knowledge :assign --to "<k>" "<repo>"` (with
  `--to main` to remove), `knowledge :list` and `knowledge :remove "<k>"`
  (files listed and confirmation required, only when no repository uses it).
- `skill :enable`/`:disable --knowledge "<k>"` and `--knowledge` on `skill :add`.
- `knowledge :import --into "<k>"` imports into a layer; the ledger stays in
  `main` and records the full layer path.
- Project-mode index `.trama/knowledge-index.md` (generated only when there is
  more than one layer) with name, repositories, path and counts per layer; the
  generated `CLAUDE.md`/`opencode.json` reference it after `main`.
- `project :doctor` note `knowledge.shadowed` and warning
  `W_KNOWLEDGE_SKILLS_ALL`; `E_KNOWLEDGE_UNKNOWN`, `E_KNOWLEDGE_EXISTS`,
  `E_KNOWLEDGE_IN_USE`, `E_KNOWLEDGE_RESERVED` and `E_MIGRATION_MCP_REPOS`.
- `docs/en|es/knowledge-layers.md`.

### Changed

- `loom.json` moves to `format: 2`; `repos[].knowledge` is validated against the
  existing layers. `project :migrate` upgrades a 1.x manifest (only the format
  number; `main` is filled when missing). An old binary reports
  `E_FORMAT_NEWER`.
- The canonical MCP files move to `format: 2` and drop `repos`: the folder is
  the selection (`knowledge/main/mcp/` reaches every repo, a layer's folder only
  its repositories). `project :migrate` removes a missing or `["*"]` filter and
  stops with `E_MIGRATION_MCP_REPOS` for a concrete list, asking to create a
  layer and move the file.
- `mcp :list` shows the layer and the effective repositories; the obsolete
  `W_MCP_UNKNOWN_REPO` and `W_MCP_REPO_REFERENCED` are gone.
- A format-1 MCP file with `repos` missing or `["*"]` is still read (the field
  is discarded) after upgrading without migrating; a concrete list is not
  materialized and reports `W_MCP_MIGRATION_PENDING`.
- A format-1 `loom.json` accepts only `knowledge: "main"`; creating, assigning
  or importing layers before `project :migrate` fails with `E_MIGRATE_PENDING`
  and asks to migrate.
- `project :migrate` backs up every layer descriptor and every
  `knowledge/<k>/mcp/*.json` it may rewrite; `knowledge :new` and `:remove`
  re-materialize so the project index is current.

### Docs

- SPEC 0.6.0 (§3.2, §4.1, §4.2, §6.6, §7, §9, §17 and the note that
  segregation is not access control); user docs for commands, JSON, errors and
  the new layers guide; this section.

## [1.2.1] - 2026-12-02

Organization move, import ledger, embedded normalization command and join/relocate fixes.

### Added

- Import ledger `knowledge/main/context/imported/ledger.json` (`format: 1`):
  `knowledge :import` records every written file (path, source, from, kind,
  sha256, date, Trama version, status) and replaces an earlier entry for the same
  path. `knowledge :imports` lists pending entries (`--all` includes settled) with
  whether the file is unchanged, changed or missing; `knowledge :settle "<path>"`
  (or `--all`) marks entries settled without deleting anything.
- Embedded `cmd-trama-normalize`, materialized for every active agent with the
  normal state/hash rules. It tells the agent to normalize only ledger-pending and
  `context/imported/` material, append or create files, never rewrite unrelated
  content and never run `loom :push`.
- `project :builtins` lists the embedded commands with their version and whether
  they are disabled or overridden; `--disable`/`--enable` store a personal opt-out
  and re-materialize. A loom file with the same name wins and `project :doctor`
  reports `builtin.overridden`.
- `loom :relocate --from "<old-url>"` when the loom origin is already the new URL
  (for example after `project :join` with the new URL) while the pointers still
  have the old one.
- `project :join` announces the destination path before cloning repositories and
  returns it as `destination` in `--json`; `--dir` is documented as the parent
  folder and the project is created at `<dir>/<name from loom.json>`.
- Brand assets: the logos and generator live in `loom/documents/brand/`; the two
  SVGs are copied to `docs/assets/` and shown above both README titles.

### Changed

- Module path, installers, download bases, workflows, README, docs and context
  move to `github.com/trama-project/...` and `https://github.com/trama-project/...`.
- The embedded command uses `source: builtin` and `version` in its canonical
  frontmatter; the canonical parser accepts those scalars.

## [1.2.0] - 2026-12-02

Pending items, relocation, adapter permissions and a stable versioning convention.

### Added

- MCP `os` filter (`windows`/`linux`; omitted means every system). The filter is
  not part of the trust hash, the server is not materialized on another system
  and `mcp :list` shows the column.
- Reserved `${TRAMA_LOOM}` reference in MCP `command`/`args`, resolved to the
  absolute loom path with native separators; invalid in `env`, `headers`, `url`
  and `oauth`. The trust hash uses the unresolved text and the prompt shows the
  resolved command.
- `project :doctor` warns `W_MCP_VAR_CHARS` when a variable used by a server that
  reaches OpenCode contains `$`, `{`, `}` or `%`; the value is examined in memory
  and never printed, stored or logged, not even its length.
- `skill :update "<id>"`: refreshes a git or path skill, keeps a pinned sha,
  moves the ref with `--ref`, replaces the pool copy atomically, updates the
  manifest, warns about scripts and re-materializes.
- Adapter permissions: `knowledge/main/adapters/opencode/opencode.json`
  (`permission`, merged into the generated file) and
  `knowledge/main/adapters/claude/settings.json` (`permissions`, materialized as
  `.claude/settings.json`). Any other key is ignored with
  `W_ADAPTER_KEY_IGNORED`; `settings.local.json` is never touched.
- `opencode.jsonc` import after a dependency-free normalization of comments and
  trailing commas; invalid JSONC is skipped with `W_IMPORT_JSONC_INVALID`.
- `loom :relocate "<url>"` (with `--dry-run`): changes the loom origin and
  rewrites every repo pointer with a scoped commit and the push lock; recognizes
  the old URL, reports repos without a clone with `W_RELOCATE_MISSING_CLONE` and
  aborts on a foreign or missing pointer.
- `repo :relocate --name "<repo>" "<url>"`: updates the URL in `loom.json` and
  the clone origin without touching the working tree.
- `project :migrate --dry-run` no longer needs the network; `network_pending`
  reports that the loom will be checked against origin when applying.

### Changed

- OpenCode 2.4.3 is the tested version.
- Windows CI runs the representative subset with `go test -short ./...`; the
  Linux job runs the full suite. The `cli` tests share one copied bare fixture.
- Explicit `.gitattributes` (`*.md`/`*.go`/`*.sh` LF, `*.ps1` CRLF) in the
  repository and in the loom.

### Fixed

- `project :link` and `loom :pull` now remove recorded materializations whose
  command, subagent, skill or MCP definition no longer exists in the loom; an
  edited copy is kept with `W_LOCAL_EDIT`.
- An adapter settings file that exists but is not valid JSON is reported with
  `W_ADAPTER_INVALID` instead of being ignored silently.
- `loom :relocate` is resumable through `pendingRelocation` in
  `.trama/state.json`; a clone without a pointer receives the new one, and
  `E_POINTER_FOREIGN` is only for a pointer that is neither the old nor the new
  URL.
- `docs/es/errors.md` and `docs/en/errors.md` are valid UTF-8 without BOM; a
  test checks every file under `docs/`.

### Docs

- Updated commands, MCP, errors, JSON, troubleshooting and import/migration docs
  in English and Spanish, including the move-to-another-organization guide.
- SPEC 0.5.0 and ADR0003 (versioning convention: structural, focused structural
  and fixes; `format` numbers stay independent and always ship a migration).

## [1.1.0] - 2026-12-02

MCP servers: the team defines them once in the loom and every agent receives
them, without secrets in the loom and without Trama ever running a server.

### Added

- Canonical MCP definition `knowledge/main/mcp/<name>.json` (`local` and
  `remote`), strict validation, `${NAME}` references only in `env`, `headers`
  and URL credentials, and `W_MCP_INVALID`/`W_MCP_UNKNOWN_REPO`.
- Translation to Claude `.mcp.json` (with the Windows `cmd /c` wrapper for
  `.cmd`/`.bat` commands) and to the generated OpenCode `opencode.json`
  (`{env:NAME}`, V2 `mcp.servers`, V1 only for a detected 1.x). V2 writes
  `disabled` and `oauth.client_id`/`client_secret`; V1 writes `enabled` and keeps
  the original oauth names.
- Per-repo selection, personal `mcp :list`/`:disable`/`:enable`, and trust for
  local servers stored by hash of `type + command + args` in `.trama/state.json`;
  the prompt states that a local MCP inherits the whole user environment.
- `knowledge :import` converts `.mcp.json` and the `mcp` section of
  `opencode.json` into canonical files, turns every literal into
  `${<SERVER>_<KEY>}`, lists the variables created and never copies the raw
  files.
- `loom :push` rejects literal MCP secrets; `project :doctor` reports missing
  variables (presence only) and executables; `repo :remove` warns when a
  definition still names the removed repo.
- `loom :push` shows the change list before committing and pushing and hides
  git's `create mode` summary.

### Fixed

- MCP `claude`/`opencode` overrides are restricted to `timeout` (and `enabled`/
  `disabled`/`oauth` for OpenCode); `oauth` text values must be `${NAME}`
  references except `scope`. Trust hashes and the push secret check include the
  overrides.
- The Windows `project :doctor` reminder now says to reopen the agent after
  creating or changing a variable and, in OpenCode 2.x, to stop its background
  service or restart the computer.

### Changed

- New English and Spanish `mcp.md`, and updated commands, JSON, errors, security
  and troubleshooting documentation, including the OpenCode service, the agent
  reading the environment, `permission bash: ask`, read-only database users and
  alphanumeric passwords for `{env:}`.

## [1.0.1] - 2026-12-01

Fixes from the first real migration of Trama itself.

### Fixed

- Canonical commands and subagents without an explicit `name` use the file name
  (without `.md`) as the name, if it is a safe segment.
- `README.md` inside `commands/` or `agents/` (and their adapter overrides) is
  ignored without warnings.
- Canonical agent maps accept one nested block such as `permission`, so OpenCode
  subagents keep `mode` and `permission` inside `opencode:`.
- Installers warn when another `trama` is earlier in `PATH`, with its path, and
  never delete it.
- `install.ps1` downloads from a local test folder with `Copy-Item` (PowerShell 7
  rejects local paths in `Invoke-WebRequest`), and exits 1 only when run as a
  file, not through `irm | iex`.

### Changed

- `getting-started.md` (en/es) explains creating an empty loom repository,
  labels every shell, places modifiers before the argument, uses the default
  `repo` agent mode and links the v0.0.0 migration.

## [1.0.0] - 2026-11-30

First stable release. Grammar and the `format: 1` files are fixed as the
compatible baseline for future 1.x releases.

### Added

- Project management: `project :new`, `:join`, `:link`, `:unlink`, `:status`,
  `:doctor` and `:migrate` with backup, restore and `--dry-run`.
- Repositories: `repo :add`, `:fetch`, `:remove`, `:list` and `:check`; scoped
  pointer commits, push lock and tree integrity rules.
- Agents: Claude Code and OpenCode drivers, repo/project modes, reference, link
  and copy strategies, `agent :add/:remove/:list`.
- Loom synchronization: `loom :pull` and `:push` with secret checks, remote
  format validation, fast-forward only and re-materialization.
- Skills: `skill :add/:list/:remove` from git (`--path`, `--ref`) or a local
  path, with safe copying and script warnings.
- Canonical commands and subagents translated per driver, with overrides and
  invalid-file warnings.
- Import: `knowledge :import --from repo|path`, `--as documents|tools`,
  `--clean ask|yes|no`, `--dry-run`, safe copy and scoped cleanup.
- Global `--json` output with a stable schema, per-command `data`, warnings and
  errors on stdout; non-interactive by default.
- Complete help per subject and action in English and Spanish.
- Installers for Windows (PowerShell) and Linux (sh) with SHA-256 verification,
  user-local installation and uninstall; draft release workflow and installer
  CI.
- English and Spanish user documentation, migration guide from v0.0.0, MIT
  license and community files.

### Security

- Trama never executes imported files or skills.
- Secrets, links and files over 1 MiB are never imported.
- Code repositories only receive pointers and recorded materializations; no
  force pushes, no `--no-verify`, no recursive deletion of user data.
