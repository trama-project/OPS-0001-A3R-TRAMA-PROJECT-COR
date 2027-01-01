# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.1.0] - 27-01-01

Trama 2.1.0 keeps the same file formats as 2.0.0: there is no migration and
each person can update on their own. It is stricter in a few places:
`loom :push` and `project :link` may stop a definition they accepted before,
`loom :push` refuses a blank message and, on Windows, an unclosed quote, and
input redirected from the null device is no longer a terminal. It is looser
in others: an unknown format family no longer stops every command, and
`mcp :show` text output changes while its JSON output only gains fields.

### Added

- `loom :push --message` accepts multiline messages written as `--message "`,
  Enter, the lines and a closing `"` in Bash and PowerShell (not in
  `cmd.exe`); the closing `"` does not have to be on its own line. A literal
  `$` requires a `'...'` message in Bash and in PowerShell, and to write inner
  quotes over several lines, open with `--message '` and close with `'`. In
  Bash a quote inside `"..."` is written `\"` or a plain `"` inside `'...'`,
  and in Windows PowerShell 5.1 a quote is written `\"` only inside `'...'`
  (PowerShell 7.3 or later accepts a plain `"` inside `'...'`). CRLF and lone
  CR become LF and leading and trailing line breaks are trimmed, in the commit
  and in `subject`; a message blank after trimming whitespace is rejected with
  `E_CLI_INVALID_VALUE` before staging, committing or pushing, even with no
  changes. Commits pass `--cleanup=whitespace` so lines starting with `#`
  survive `commit.cleanup=strip`. On Windows an unclosed quote in the raw
  command line of `loom :push` fails with `E_CLI_UNCLOSED_QUOTE` and exit 2
  before grammar errors, except with `--help`. Help and docs updated.
- `mcp :add` replaces placeholder markers (a complete `<...>` value of at most
  60 characters with safe characters, or marker words with an optional known
  token prefix) in a sensitive position or with token shape by `${NAME}`
  before the secret checks, without writing the marker or showing the value;
  it warns `W_MCP_PLACEHOLDER` (`name`, `var`) in text and `--json`.
- `W_MCP_SECRET` (`name`, `path` = `loom/knowledge/<k>/mcp/<name>.json`): a
  definition with a literal secret is omitted after choosing the winning layer
  (`:link` asks no trust, writes nothing and withdraws what it had written;
  locally edited agent files stay with `W_LOCAL_EDIT`), keeps the loom file
  untouched, is reported even when it reaches no active agent, and `:doctor`
  reports the same finding without checking its variables or executable.
- `mcp :list` uses the same mask as `mcp :show` (including URL path tokens,
  connection strings, JSON text and embedded flags or assignments) and lists no
  agents for an omitted server.
- `mcp :show` accepts no name and lists every server grouped by knowledge
  layer (`main` first, then alphabetical, headers per layer, servers by name,
  layers without servers omitted); damaged files, invalid names, links and
  folders are reported by name and reason without content and links are never
  followed. `--main` and `--knowledge <layer>` filter by layer (`--main` is
  `--knowledge main`; an unknown layer is `E_KNOWLEDGE_UNKNOWN` with its own
  message naming the layer and how to create it, without a repository; a name
  not found in the filter is `E_MCP_UNKNOWN`). Empty results with no name print
  a message and exit 0 (`servers: []` in `--json`). `--hide` is the default and
  `--reveal` shows real values only on a real terminal: `--json` and a
  non-terminal stdout (pipe, file, `/dev/null`, `NUL`) fail with
  `E_MCP_REVEAL` (exit 2) before opening the project, reading files or reading
  variables. `--main` with `--knowledge` and `--hide` with `--reveal` fail with
  `E_CLI_FLAG_CONFLICT` naming the two modifiers (a boolean
  written as `=false` does not count). Help and completion know the four
  modifiers.
- Variable lines of `mcp :show` use fixed, untranslated states
  `[DEFINED - SET]`, `[DEFINED - UNSET]` and `[UNDEFINED - UNSET]`; the shown
  definition replaces each `${NAME}` reference in place (in `env`, `headers`,
  `args`, `url` and any other string) with `NAME <state>` in one pass while
  `${TRAMA_LOOM}` and unlisted references stay. With `--reveal`, values replace
  references in the definition (or `NAME <state>` when empty or undefined), the
  `***` mask is removed from the definition and translations (damaged-file
  reasons stay masked); translations always keep `${NAME}` / `{env:NAME}`
  references and never substitute values or state labels, while literal secrets
  from the definition appear unmasked. Cc/Cf characters are escaped in variable
  lines (`\n`, `\t`, `\u001b`, `\u202e`; invalid UTF-8 as `\xNN`) and as JSON
  escapes in the definition and translations (`&`, `<`, `>` stay literal), and
  values are never stored, written or shown in errors or warnings. Translations
  appear only when a name is requested. `--json` keeps `${NAME}` and `***`,
  adds `set` to variables and `name` to servers, keeps top-level `name` empty
  when no server is requested and omits `claude`/`opencode` without a name.
  Variable values are read only by `mcp :show`. An agent that
  creates its own terminal can reveal values and what is revealed stays in the
  console history; in Git Bash/mintty stdout is a pipe, so use PowerShell or
  `cmd.exe`. Docs (English and Spanish) updated.
- `--transport ssh|https` on `project :join` and `repo :fetch` chooses the URL
  form used for new clones: `https://host[:443]/path` becomes `git@host:path`
  with `ssh`, and `git@host:path`, `ssh://git@host[:22]/path` or
  `ssh://host[:22]/path` becomes `https://host/path` with `https`. Nothing is
  remembered and without the option each URL is cloned as written; existing
  clones are not touched. Host and path are kept as written (including
  `.git`), and only the default ports and the `git` user (or no user in
  `ssh://`) are converted. The converted URL only goes to `git clone` and its
  `origin`; `loom.json`, pointers and `state.json` keep the original URL.
  Non-default ports, another SSH user, IPv6 hosts, paths starting with `~` or
  `/` in the `git@host:` form, paths with `%`, `?`, `#` or `\`, and other
  schemes are cloned as written and reported once per distinct URL with the
  new warning `W_TRANSPORT_UNCHANGED` (`url`, `transport`), in text and
  `--json`, without changing the exit code. Azure DevOps and hosts whose SSH
  path differs from the HTTPS path are not supported.
- `W_FORMAT_FAMILY_UNKNOWN`: readable project files of an unknown format family
  warn once per command and family (`files`, `family`, `supported`) in text and
  `--json`, without stopping read-only commands.

### Changed

- One secret detector is used by `loom :push`, the final `mcp :add` check,
  `:link` and `project :doctor`: it covers tokens, connection strings
  (`Password=`/`Pwd=`), JSON text with a sensitive key, embedded flags or
  assignments (including in `sh -c`) and single-dash values after a sensitive
  flag in `command` and `args` (keeping the existing preserved-assignment
  exception, which applies to every caller: a sensitive assignment
  `NAME=value` or `--flag=value` is kept whole when the value before the first
  shell separator is one or more `${NAME}` references (optionally quoted or
  after `Bearer`), `***`, `true`, `false` or `none`, and nothing after that
  separator is a literal secret or a literal assignment value). URL tokens in the path, literal strings and
  keys of `oauth` and the overrides, and keys of `env`/`headers` are covered
  too. A single-letter short option (`-v`) is not a value and a value starting
  with `--` stays a flag, also in `mcp :add`. It does not detect `-k <secret>`,
  a token without a known prefix in a URL path, nor a value starting with `--`
  after a sensitive flag; placeholder markers still count as literal secrets in
  a hand-written file. `knowledge :import` is unchanged and can still write a
  definition that `loom :push` rejects or `:link` now omits. Docs (`mcp.md`,
  `security.md`, `errors.md` in English and Spanish) updated.
- `mcp :add` prints a definition command for each missing variable that hides
  the value while it is typed and defines it for the current session and new
  sessions: Bash keeps its command; on Linux zsh and fish use their own forms
  and any other value or an empty `SHELL` (the login shell's base name) uses
  Bash; Windows always uses PowerShell 5.1/7 regardless of `SHELL` (hidden
  `Read-Host -AsSecureString`). It warns that the value is stored in plain
  text: Bash in `~/.bashrc`, zsh in `.zshrc` or `$ZDOTDIR/.zshrc` and fish in
  fish universal variables `~/.config/fish/fish_variables`; Windows has no
  notice. `--json` gains no fields and `set_command` follows the shell. Docs
  (English and Spanish) list the four forms, explain the `SHELL` choice, that
  `cmd.exe` cannot hide input and requires PowerShell, and that PowerShell and
  fish show one mask character per typed character and that pasting into the
  PowerShell console requires checking the complete value.
- Unknown format families in project files no longer stop every command: Trama
  decodes them strictly, uses them when the shape is known, and warns;
  unreadable files and any write or delete of one of those files still stop
  with `E_FORMAT_NEWER` before any effect. `project :status` and `:doctor` warn
  with exit 0, `project :link` keeps reading when it does not write that file,
  and `project :migrate` (also `--dry-run`) and `loom :push` still stop.
  `cherenkov-2` and the global configuration keep their previous behavior.
- Docs explain that the `-1 → -2` migration step of 1.0 manifests and 1.2 MCP
  files rewrites the whole document (key order and `&` escaping may change,
  same content); only the Cherenkov step preserves bytes.

### Fixed

- Only `< /dev/null` and `< NUL` changed: they are no longer treated as
  terminals (files and pipes were already treated as no terminal). Questions
  and interactive git now use one real terminal check, so a null device behaves
  as no terminal (no `mcp :add` questions or paste hint, and git runs with
  `GIT_TERMINAL_PROMPT=0`). Color detection is unchanged.
- A negated flag whose first word is `no` and has more words (`--no-auth`,
  `--no-password`, `--no_token`, `--noAuth`) is not sensitive for detection,
  conversion, mask and import, unless its value carries a recognizable token.
- `project :migrate` checks the loom (clean and not behind `origin`) only when
  a file under `loom/` is pending: with only state, pointers or the global
  configuration pending it migrates them even if the loom is dirty or behind,
  and with nothing pending it reports up to date without inspecting the loom.
  `--dry-run` reports `network_pending` only when a loom file is pending.
- When the project is up to date, `project :migrate` also retries unpushed
  pointer migration commits (never with `--dry-run`) and emits
  `W_PUSH_FAILED`/`W_PUSH_SKIPPED` in text and `--json` with exit code 0; a
  migration commit already present in any local remote reference does not warn
  again, even on a branch without upstream (`git log --format=%s HEAD --not
  --remotes`). The push lock still requires every unpushed commit to carry
  `Trama-Generated: true` and never forces.
- An up-to-date `project :migrate` reminds to publish the migrated loom (the
  existing `loom :push` line; `--json` field `loom_unpublished`, always
  present) when a modified versioned loom format file (`loom.json`, a layer
  `knowledge.json`, a canonical MCP file or the ledger) has a working `format`
  newer than `HEAD`; a change that does not raise the format does not count
  and read errors count as false.
- A command that names a knowledge layer that does not exist (`mcp :add`,
  `mcp :remove`, `knowledge :remove`, `skill :add` and others) no longer
  reports an empty repository name; the code is still `E_KNOWLEDGE_UNKNOWN`.

## [2.0.0] - 2026-12-31

Trama 2.0 reads formats as a family plus a version and writes
`"format": "cherenkov-1"` in all seven file types: `loom.json`,
`knowledge.json` of every knowledge layer, canonical MCP files, pointers,
`state.json`, the import ledger and the global configuration. It adds
`mcp :add`, `mcp :show` and `mcp :remove` (including registry `server.json`),
MCP references in `args` and `url`, common `oauth` and OpenCode `timeout`
translation, installer release and format pins, and safer migrations. See the
upgrade guide: [Upgrading to 2.0](docs/en/upgrading-to-2.0.md)
([en español](docs/es/upgrading-to-2.0.md)).

### Breaking changes

- Every Trama file now uses the family-plus-version format, and Trama 2.0
  writes only `cherenkov-1` in all seven file types. Trama 1.7.0 does not
  understand Cherenkov and answers "invalid format" (`E_FORMAT_INVALID`), so
  the whole team must update to 2.0 before pulling a migrated loom. There is no
  backward migration.
- Old numeric formats are still read: `project :doctor` and `project :status`
  warn and exit 0, while every other project command stops with
  `E_MIGRATE_PENDING` in text and `--json` (including read-only commands),
  except `loom :pull`, `loom :push` (which only warns), `project :join`,
  `project :migrate`, `help`, `--version`, `config` and completion. `loom :pull`
  and `project :join` work on an old loom and write `state.json` in
  `cherenkov-1` without rewriting the loom or pointers.
- A format-1 MCP definition with a concrete `repos` list cannot be migrated
  automatically: `project :migrate` stops with `E_MIGRATION_MCP_REPOS` and asks
  to create a knowledge layer, move the file to `knowledge/<layer>/mcp/` and
  retry. An MCP definition with a `${` in `args` that is not a `${NAME}`
  reference gets `W_MCP_ARGS_REF` and may be invalid after migration until its
  arguments are fixed.

### Added

- `mcp :add`, `mcp :show` and `mcp :remove`. `mcp :add` reads a JSON/JSONC block
  from stdin, a terminal paste or `--file` (regular, at most 1 MiB; UTF-8,
  UTF-16 LE/BE with BOM, CRLF/CR, Markdown fences and JSONC), accepts full
  (`mcpServers`, `servers`, `mcp`, `mcp.servers`), fragment and unnamed single
  forms (`--name`), rejects duplicate keys and unsupported fields (`cwd`
  suggests the full path in `args` or a variable), converts `env`/`headers`/`args`/`url` to canonical references
  (preserving existing references, avoiding collisions and reserved names),
  strips defaults into non-secret suggestions, rejects recognizable literal
  secrets without showing values, strips `cmd /c npx|pnpm|yarn`, and writes only
  `knowledge/<layer>/mcp/<name>.json` exclusively with `E_MCP_EXISTS` for any
  existing name (also case-only or damaged). It reports the detected form,
  servers, variables (defined or missing, where used, suggested) with a Bash or
  PowerShell command to define each missing variable, `W_MCP_VAR_CLAUDE_EMPTY`
  for remote credential variables, and the next command. `mcp :show` reports
  each layer's path, canonical definition (secrets masked with `***`), systems,
  repos, trust, opt-out, variables and Claude/OpenCode translations, reporting
  invalid files by reason only. `mcp :remove` removes a regular file after
  confirmation (unique layer without `--knowledge`; links, folders and
  multi-layer names are refused; `--json` cancels). New codes
  `E_MCP_EXISTS`, `E_MCP_INPUT`, `E_MCP_FORM`, `E_MCP_FIELD`, `E_MCP_SECRET`,
  `E_MCP_NAME`, `E_MCP_AMBIGUOUS`, `E_MCP_NOT_REGULAR` and
  `W_MCP_VAR_CLAUDE_EMPTY`; docs, help, completion and JSON output updated.
- `mcp :add` reads registry `server.json` files: accepted schema versions
  `2025-09-16`, `2025-09-29`, `2025-10-11`, `2025-10-17` and `2025-12-11`
  (missing `$schema` assumes `2025-12-11` and says so), rejects `2025-07-09`
  snake_case, other/newer versions, drafts, invalid `$schema` URLs and
  snake_case keys without `$schema` with `E_MCP_SCHEMA`, ignores metadata,
  validates used field types and converts npm (stdio) packages to
  `npx -y <package>@<version>` (including `-p`/`--package` binary form,
  `runtimeArguments` restrictions and `-y`/duplicate checks) and
  `streamable-http` remotes with `url`/`headers`. Non-usable options (`mcpb`,
  `pypi`, `oci`, `nuget`, npm with other transport, `sse`, …) are listed as
  omitted by type; several usable options are listed and asked on a terminal
  (error listing them without a terminal or with `--json`, never chosen
  silently); names derive from the part of `name` after `/` unless `--name`
  is passed. Variables `{x}` become `${NAME}` (env collisions/reserved
  names, `Bearer {x}`/`{x}`/whole-header headers, fixed/placeholder/named
  arguments, URL substitutions, choices, non-secret suggestions, `isRepeated`
  reported once and `HasLiteralSecret` on final bytes); optional variables
  are asked on a terminal (`Include <name>? [y/N]`, default no) and otherwise
  omitted and listed, while URL variables and variables of included templates
  are included without asking. Output and `--json` add the chosen/omitted
  options, derived name, assumed schema version, omitted optionals and
  repeatable arguments. New codes `E_MCP_SCHEMA` and `E_MCP_OPTION`; docs, help
  and JSON updated.
- MCP definitions support `${NAME}` references in `args` and anywhere in
  `url` (including a URL starting with `${NAME}` followed by nothing, `/`, `?`,
  `:` or `://`), `Bearer ${NAME}` in `headers`, sorted unique `References()`
  across `env`, `headers`, `args` and `url`, and a common remote `oauth` block
  (`clientId`, `scope`, `callbackPort`, `authServerMetadataUrl`) translated for
  Claude Code (`scopes`, camelCase) and OpenCode (V2 snake_case, V1 without
  `authServerMetadataUrl` with `W_MCP_OPTION_UNSUPPORTED`). The metadata URL
  must be a clean literal `https://` URL without userinfo or sensitive
  query/fragment parameters with literal values; in `opencode.oauth` a clean
  literal `authServerMetadataUrl`/`auth_server_metadata_url` is also accepted
  alongside `${NAME}`. `opencode.oauth`
  still replaces the common block and V2 translates `clientId`, `clientSecret`,
  `callbackPort`, `redirectUri` and `authServerMetadataUrl`; `callbackPort` may
  be an integer. OpenCode `timeout` accepts a number or a `startup`/`catalog`/
  `execution` object and is translated per layout (V2 expands a positive number
  and omits `0`; V1 keeps numbers and picks `catalog`, `startup` or `execution`
  from an object with `W_MCP_OPTION_UNSUPPORTED`). OpenCode now also translates
  references in `args` and `url` (`{env:NAME}`).
- MCP materialization (including `project :link`, `agent :add`, `mcp
  :enable/:disable`, `loom :pull` and `--json`) warns `W_MCP_VAR_MISSING`
  (`name`, `var`) for each undefined reference of a server reaching an active
  agent, checking presence only without blocking or duplicates; `project :doctor`
  keeps its single finding. `W_MCP_OPTION_UNSUPPORTED` (`name`, `option`) is
  reported only for an active OpenCode 1.x agent.
- `knowledge :import` improves MCP conversion: `Bearer ` headers (also a
  lowercase `bearer ` prefix, written as `Bearer `) keep the prefix
  (`Bearer ${X}` / `Bearer {env:X}` → `Bearer ${X}`, literal → `Bearer
  ${SERVER_KEY}`); `${env:X}` and `{env:X}` convert only as the whole value or
  after `Bearer ` in `env`/`headers` and in position in `args`/`url`; bare
  `Name: value` arguments are headers only when `Name` matches
  `^[A-Za-z][A-Za-z0-9-]*$`, while `--header X`, `--header=X`, `-H X` and
  `-H=X` are handled explicitly and other arguments are left untouched;
  defaults `${X:-value}` become `${X}` with `W_IMPORT_MCP_DEFAULT` (value
  discarded and never shown); literal secrets in `args` and URL query/fragment
  become references and are always caught before reaching the loom;
  SSE/WebSocket, `cwd`, `envFile`, `inputs`, `headersHelper` and `${input:…}`
  omit the server with `W_IMPORT_MCP_SKIPPED` (for `cwd`, suggesting the full
  path in `args` or a variable); `timeout`, `enabled`/`disabled` and `oauth`
  map to overrides or the common block. `oauth` becomes common when it only
  has valid literal common keys (`clientId` optional); a Claude source never
  writes `opencode.oauth` (invalid/empty blocks are dropped, non-common fields
  omitted with `W_IMPORT_MCP_FIELD`), while an OpenCode source keeps a clean
  literal `authServerMetadataUrl` in its fallback override. Unknown fields warn
  `W_IMPORT_MCP_FIELD` with field names only. Imported definitions always pass
  the push secret check.
- `project :migrate` (also `--dry-run`) warns `W_MCP_ARGS_REF` (`name`, `path`)
  for each pending MCP whose `args` contains a `${` that does not open a
  `${NAME}` reference, without showing the argument or blocking migration.
- `project :migrate` now checks every pending pointer (ownership, links,
  repository state and git identity) before writing anything or taking a
  backup. Migrated pointers and files are kept when a later pointer commit
  fails, uncommitted pointers are restored, nothing is published, and
  `E_MIGRATE_FAILED` reports `confirmed`, `pending` and `backup` with the
  `trama loom :push` + `trama project :migrate` remedy.
- `project :migrate` pushes every committed pointer after committing all of
  them. A failed push keeps the commit, warns `W_PUSH_FAILED` with the
  repository name (also in `--json` via `params.repo`), continues with the other
  repositories and exits 0. Push-skipped warnings from `project :migrate` also
  name the repository. A rerun of `project :migrate` only retries repositories
  that have an unpushed migration pointer commit (or a migration subject in
  `HEAD` when there is no upstream), reporting skipped or failed pushes with
  the repository name; it does this only while something is still pending
  migration, and with nothing left to migrate it reports up to date and pushes
  nothing. It does nothing for other unpushed commits.
- Pending migrations detect the `knowledge.json` of every knowledge layer and
  the import ledger (`kind: ledger`); a broken JSON file names its path. The
  migration backup includes the ledger as `ledger.json`, while older backups
  without it still restore and prune.
- Installers can pin the release and formats. `TRAMA_VERSION` accepts
  `N.N.N` or `vN.N.N` (any case of the leading `v`, optional `-[0-9A-Za-z.]+`
  suffix, surrounding spaces ignored) and fixes the `vv1.7.0` double-`v` bug;
  empty or `latest` installs the latest. `TRAMA_FAMILY` accepts `cherenkov` or
  `legacy`; `TRAMA_FORMATS` accepts comma-separated `type=version` pins for
  `loom`, `knowledge`, `mcp`, `pointer`, `state`, `ledger` and `config`
  (`N`, `-N` or `<family>-N`, empty entries ignored). Both scripts share the
  same release table between `# >>> trama release table >>>` and
  `# <<< trama release table <<<`; tests check the tables match, the last row
  matches every supported format and the first `CHANGELOG.md` section, and
  `CONTRIBUTING.md` tells each release to add its row. All pins are validated
  and resolved before asking, downloading or writing anything; a family or
  format pin chooses the newest matching release and prints its version and
  formats, and with `TRAMA_VERSION` too that version must be in the table and
  satisfy the pins (the error shows what it writes). Impossible or invalid pins
  change nothing; a failed download names the version and says nothing was
  installed. The resolved version drives tab-completion gating, and
  `TRAMA_DOWNLOAD_BASE` still overrides the URL.
- Linux installer PATH setup: when the install folder is not in `PATH`, the
  default `~/.local/bin` gets a marked `# >>> trama path >>>` /
  `# <<< trama path <<<` block at the end of the shell profile (`~/.bashrc`,
  the same `.zshrc` as completion, or `conf.d/trama-path.fish`), independently
  of `TRAMA_COMPLETION` and without asking, then prints the `source` command.
  It never duplicates the block and skips profiles with an active `.local/bin`
  PATH line; incomplete markers, unwritable or foreign profiles, `/nix/store`
  links, immutable profiles, `sudo` and unsupported shells warn and show the
  command without blocking the installation. With `TRAMA_INSTALL_DIR` the
  profile is not edited and the exact command is printed (`.bashrc`, `.zshrc`
  or `fish_add_path`); `--uninstall` keeps the PATH block and says so. On
  Windows, `TRAMA_INSTALL_DIR` not already in the user PATH prints (without
  running it) a PowerShell 5.1 command that adds it without duplicates and
  preserving `%VAR%` references (`DoNotExpandEnvironmentNames`, `ExpandString`).

### Changed

- Formats are now family plus version (`internal/formatid`): the historic
  numeric formats stay numbers on disk (`2`, `1`) and are displayed as `-1`,
  `-2`, while a named family is written and displayed as `<family>-<version>`
  (for example `cherenkov-1`). A number `<= 0`, `null` or a missing key means no
  format; any other shape is invalid, including quoted numbers such as `"1"`.
  A well-formed text of an unknown family stops every path with
  `E_FORMAT_NEWER` and the new `error.format.family_unknown` message (with
  `file`, `found`, `family` and `supported`), asking to update Trama. Migration
  registries accept only immediate successors (next version of the same family
  or version 1 of the family whose predecessor is the source) and reject jumps
  and duplicates. All displayed formats use the text form, and
  `project :migrate --json` returns `from` and `to` as strings.
- Trama now writes only `cherenkov-1` in all seven file types (`loom.json`,
  `knowledge.json`, canonical MCP files, pointers, `state.json`, the import
  ledger and the global configuration) and registers the `cherenkov` family
  after the numeric one. New migrations move the last numeric format to
  `cherenkov-1` (`loom.json` and MCP keep `-1 → -2` first; knowledge, pointer,
  state, ledger and config go `-1 → cherenkov-1`). The Cherenkov step changes
  only the top-level `format` value using `json.Decoder` positions: every other
  byte stays intact (key order, indentation, unescaped `&` and `<`, numbers and
  final newline, also after `-1 → -2`); with repeated or case-variant `format`
  keys it changes the last matching key Go reads. MCP `-1` with a concrete
  `repos` list still stops with `E_MIGRATION_MCP_REPOS`.
- One `project :migrate` upgrades 1.0.0, 1.2.0 and 1.7.0 projects, including
  the global configuration (`kind: config`, copied to `config.json.bak`, outside
  the project backup, counted in `migrated`, ignored when missing, damaged or of
  an unknown family, and `W_CONFIG_WRITE_FAILED` on write failure without
  undoing the project migration). Rerunning it on a migrated project reports up
  to date without writing, backing up or committing. A backup taken before a
  migration still restores byte for byte and keeps its integer `manifest.json`.
- New keys `error.migrate.pending_pull` (a current pointer with a pending
  `loom.json`) and `error.migrate.pointer_remote` (`project :migrate` finds a
  current pointer on `@{u}` with `git fetch`/`git show`, except `--dry-run`)
  ask to pull or publish the loom and repeat. `cherenkov-2` is newer
  (`error.format.newer`) and an unknown family such as `casimir-1` gives
  `error.format.family_unknown`. `config.Load` keeps strict decoding after the
  in-memory migration, and `config :lang` writes `cherenkov-1` with
  `config.json.bak`.

### Fixed

- `loom :push` now refuses a changed MCP file it cannot review — invalid JSON,
  a duplicate key in any object, root not an object, unknown top-level field,
  wrong type in any known field, override key not allowed, or `oauth` with an
  unknown field or wrong type — with `E_FORMAT_INVALID` naming its relative path
  and never showing values, instead of publishing an invalid file without a
  secret check. It also detects literal secrets in sensitive `args`
  (`--name=value`, `--name value`, `NAME=value`), `--header`/`-H` headers
  (separate or with `=`; bare `Name: value` only for `^[A-Za-z][A-Za-z0-9-]*$`),
  `Bearer <literal>`, literal URL passwords, sensitive query/fragment
  parameters and a sensitive `authServerMetadataUrl`/`auth_server_metadata_url`.
  Empty values, `true`, `false`, `none`, `${NAME}`, `Bearer ${NAME}` and
  references-only values are not secrets. Nothing is committed.
- A damaged canonical MCP file (unreadable or without a valid `format`) is no
  longer a pending migration: `:link`, `:doctor`, `loom :pull`, `mcp :list` and
  `project :migrate` continue with `W_MCP_INVALID` (`mcp.invalid` finding in
  doctor) naming its relative path (`loom/knowledge/<layer>/mcp/<name>.json`),
  plus the server name and reason, and its materialization is removed. A newer
  format still stops.
- P26 in `mcp :add` only: a sensitive `NAME=value` or `--flag=value` argument
  whose value (without a leading `Bearer `) has spaces, `; & | < >`, a line
  break, a backtick or `$(` is preserved whole only when the part before the
  first separator is non-empty and a reference or `true`/`false`/`none`, and
  the rest has no literal secret (value/flag detectors, URL credentials,
  `Bearer <literal>`, `-H`/`--header` line) and no `=` followed by a literal
  value; otherwise it is rejected with `E_MCP_SECRET` without showing the
  value, asking for the `${NAME}` reference when the prefix is empty or literal
  and saying the argument mixes a variable with other literal values when the
  prefix is already a reference (`knowledge :import` unchanged).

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

## [1.5.2] - 2026-12-18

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
