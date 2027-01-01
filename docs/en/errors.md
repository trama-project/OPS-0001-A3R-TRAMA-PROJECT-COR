# Errors and warnings

Codes are stable and language-independent. The message is translated; the
parameters are in the JSON output and in the dictionary. Run the command with
`--json` to see `code`, `params` and `message`.

Common fixes:

- CLI usage errors exit 2: check `trama <subject> --help`.
- `E_PROJECT_NOT_FOUND`: run commands inside a project root.
- `E_MIGRATE_PENDING`: run `trama project :migrate` (after `trama loom :push` if the loom is dirty; `loom :push` only warns about pending migrations).
- `E_LOOM_BEHIND`: run `trama loom :pull` before pushing.
- `E_LOOM_FILE_TOO_LARGE`: `loom :push` found changed files over 100 MB (`{files}`); nothing was committed. Remove them from the loom or use Git LFS by yourself.
- `E_GIT_IDENTITY`: configure `user.name` and `user.email`.
- `E_IMPORT_EXISTS`: remove or rename `context/imported/<source>`.

## Codes

- `E_AGENT_ACTIVE` — `agent :add` found the agent already active in `{mode}` (one mode at a time, `repo` or `project`). Run `trama agent :remove <agent>` and then `trama agent :add --mode <repo|project> <agent>` to change its mode or repositories.
- `E_AGENT_NOT_ACTIVE` — see the command help and the message parameters.
- `E_AGENT_NOT_DECLARED` — see the command help and the message parameters.
- `E_AGENT_UNKNOWN` — see the command help and the message parameters.
- `E_CLI_ARG_POSITION` — see the command help and the message parameters.
- `E_CLI_DUPLICATE_FLAG` — see the command help and the message parameters.
- `E_CLI_FLAG_CONFLICT` — modifiers that cannot be used together (`--colorfull` with `--offcolor`, `--main` with `--knowledge` and `--hide` with `--reveal` in `mcp :show`; the message names both modifiers and a boolean written as `=false` does not count). Exit 2.
- `E_CLI_INVALID_VALUE` — see the command help and the message parameters. For `loom :push`, a `--message` that is empty after trimming whitespace (`error.cli.message_blank`) is rejected before staging, committing or pushing.
- `E_CLI_MISSING_ACTION` — see the command help and the message parameters.
- `E_CLI_HELP_TRAILING` — `--help` (or an alias) was followed by more tokens (`{suggestion}`); help must be the last token. Exit 2.
- `E_CLI_MISSING_ARG` — see the command help and the message parameters.
- `E_CLI_MISSING_VALUE` — see the command help and the message parameters.
- `E_CLI_MULTIPLE_ACTIONS` — see the command help and the message parameters.
- `E_CLI_NOT_IMPLEMENTED` — see the command help and the message parameters.
- `E_CLI_TOO_MANY_ARGS` — see the command help and the message parameters.
- `E_CLI_UNCLOSED_QUOTE` — `loom :push` received a command line with an unclosed quote (for example `--message "` in `cmd.exe`); the message would arrive cut off. `cmd.exe` cannot write a multiline message: use PowerShell. A quote inside the message is written `\"` in bash inside `"..."` or a plain `"` inside `'...'` (a `\"` inside `'...'` keeps the backslash), and in Windows PowerShell 5.1 it is written `\"` only inside a `'...'` message (a plain `"` inside `'...'` is lost silently); PowerShell 7.3 or later passes a plain `"` inside `'...'` as is, without a backslash. A literal `$` requires a `'...'` message in bash and in PowerShell, and to write inner quotes over several lines, open with `--message '` and close with `'`. Exit 2.
- `E_CLI_UNKNOWN_ACTION` — unknown action; `{suggestion}` may point to the closest valid action.
- `E_CLI_UNKNOWN_FLAG` — unknown modifier or global flag; a help-flag typo suggests `--help` in `{suggestion}`.
- `E_CLI_UNKNOWN_SUBJECT` — unknown subject; `{suggestion}` may point to the closest valid subject.
- `E_CONFIG_INVALID_LANG` — see the command help and the message parameters.
- `E_CONFIG_NO_DIR` — see the command help and the message parameters.
- `E_CONFIG_UNREADABLE` — see the command help and the message parameters.
- `E_FORMAT_INVALID` — invalid or unreadable JSON or format in `{file}`. A format must be a number (historic family) or `<family>-<version>` text; quoted numbers such as `"1"` are invalid. `loom :push` uses it to refuse a changed MCP file it cannot review (`{file}` is its relative path) before committing anything: invalid JSON, a duplicate key in any object, a root that is not an object, an unknown top-level field (`repos` is admitted), a wrong type in any known field, an override key not allowed, or an `oauth` with an unknown field or wrong type. It never shows values.
- `E_FORMAT_NEWER` — a file uses a newer format of a known family than this binary understands (`error.format.newer`) or a format of an unknown family that cannot be read (`error.format.family_unknown`; `{file}`, `{found}`, `{supported}` and `{family}`), and nothing was modified. A readable unknown-family file warns `W_FORMAT_FAMILY_UNKNOWN` and is read; any command that would write or delete it, `project :migrate` and `loom :push` stop with `E_FORMAT_NEWER`. Update Trama.
- `E_GIT_AUTH` — see the command help and the message parameters.
- `E_GIT_FAILED` — see the command help and the message parameters.
- `E_GIT_HOOK_FAILED` — see the command help and the message parameters.
- `E_GIT_IDENTITY` — see the command help and the message parameters.
- `E_GIT_MISSING` — see the command help and the message parameters.
- `E_GIT_TIMEOUT` — see the command help and the message parameters.
- `E_GIT_TOO_OLD` — see the command help and the message parameters.
- `E_GUARD_PATH` — see the command help and the message parameters.
- `E_IMPORT_EXISTS` — see the command help and the message parameters.
- `E_IMPORT_SOURCE` — see the command help and the message parameters.
- `E_IMPORT_UNKNOWN` - `knowledge :settle` names a path that is not in the import ledger (`{path}`).
- `E_KNOWLEDGE_EXISTS` - `knowledge :new` names an existing layer.
- `E_KNOWLEDGE_IN_USE` - `knowledge :remove` names a layer still assigned to repositories (`{repos}`).
- `E_KNOWLEDGE_RESERVED` - `knowledge :new` or `:remove` names the reserved base `main`.
- `E_KNOWLEDGE_UNKNOWN` - a repository in the manifest names a layer that has no `knowledge/<k>/knowledge.json` (the message names the repository), or a command (`mcp :add`, `mcp :remove`, `mcp :show --knowledge`, `knowledge :remove`, `skill :enable`/`:disable`, `skill :add`, `knowledge :import`) names a layer that does not exist (its own message names the layer and how to create it, without a repository).
- `E_LOOM_BEHIND` - see the command help and the message parameters.
- `E_LOOM_DIRTY` — see the command help and the message parameters.
- `E_LOOM_DIVERGED` — see the command help and the message parameters.
- `E_LOOM_NO_REMOTE` — see the command help and the message parameters.
- `E_LOOM_FILE_TOO_LARGE` — `loom :push` found changed files over 100 MB (`{files}`); nothing was committed. Exit 1.
- `E_LOOM_SECRET_SUSPECT` — `loom :push` found a literal secret in an MCP file (or another secret-like file): literal values or keys in `env`/`headers`, URL credentials and recognizable tokens anywhere in a URL (including the path), sensitive arguments (`--name=value`, `--name value`, `NAME=value`), single-dash values after a sensitive flag (`--api-key -abc123`), `--header`/`-H` headers with sensitive names (separate or with `=`; a bare `Name: value` is a header only when `Name` matches `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`, literal URL passwords, sensitive query/fragment parameters with literal values, tokens, connection strings (`Password=`/`Pwd=`) and JSON text with a sensitive key in `args`, embedded flags or assignments (including inside `sh -c`) in `args`, every detector also applied to `command`, and literal strings or keys of `oauth` and the overrides. A negated flag (`--no-…`) is not sensitive unless its value carries a recognizable token. Empty values, `true`, `false`, `none`, `${NAME}`, `Bearer ${NAME}` and values made only of references are not secrets; placeholder markers still count as literal secrets in a hand-written file. The same detector is used by `mcp :add`, `:link` and `project :doctor`. It does not detect `-k <secret>`, a token without a known prefix in a URL path, nor a value starting with `--` after a sensitive flag. The message names the file, never the value; nothing is committed.
- `E_MIGRATE_BROKEN` — see the command help and the message parameters.
- `E_MIGRATE_FAILED` — a migration write or commit failed. With `{backup}` the backup was restored; when a later pointer commit fails, the message also carries `{confirmed}` and `{pending}`, keeps earlier commits and migrated files, restores uncommitted pointers and publishes nothing: run `trama loom :push` and then `trama project :migrate` again.
- `E_MIGRATE_MISSING` — see the command help and the message parameters.
- `E_MIGRATE_PENDING` — a project command found files that need migration (`{files}`); nothing was written. `project :doctor` and `project :status` only warn (exit 0); `project :join`, `project :migrate`, `loom :pull`, `loom :push` (warns only), `help`, `--version`, `config` and completion are exempt. If a pointer is already `cherenkov-1` while `loom.json` is pending, the key is `error.migrate.pending_pull` (`repo`) and asks for `loom :pull` or, if the loom is already current, to publish it with `loom :push` or run `project :migrate`. If a pointer is already updated on the remote during `project :migrate`, the key is `error.migrate.pointer_remote` (`repo`): run `git pull` in that repository and repeat.
- `E_POINTER_FOREIGN` — see the command help and the message parameters.
- `E_POINTER_MISSING` — see the command help and the message parameters.
- `E_POINTER_NOT_OURS` — see the command help and the message parameters.
- `E_PROJECT_DIR_NOT_EMPTY` — see the command help and the message parameters.
- `E_PROJECT_INSIDE_REPO` — see the command help and the message parameters.
- `E_PROJECT_INVALID_NAME` — see the command help and the message parameters.
- `E_PROJECT_NESTED` — see the command help and the message parameters.
- `E_PROJECT_NOT_FOUND` — see the command help and the message parameters.
- `E_REPO_BUSY` — see the command help and the message parameters.
- `E_REPO_EXISTS` — see the command help and the message parameters.
- `E_REPO_FETCH_FAILED` — see the command help and the message parameters.
- `E_REPO_INVALID_NAME` — see the command help and the message parameters.
- `E_REPO_MISSING` — see the command help and the message parameters.
- `E_REPO_MISSING_CLONES` — see the command help and the message parameters.
- `E_REPO_NOT_FOUND` — see the command help and the message parameters.
- `E_SKILL_EXISTS` — see the command help and the message parameters.
- `E_SKILL_INVALID` — see the command help and the message parameters.
- `E_SKILL_MISSING` — see the command help and the message parameters.
- `E_SKILL_SOURCE` — see the command help and the message parameters.
- `E_STORE_NOT_FOUND` — see the command help and the message parameters.
- `E_STORE_READ` — see the command help and the message parameters.
- `E_STORE_WRITE` — see the command help and the message parameters.
- `E_URL_INVALID` — see the command help and the message parameters.
- `E_URL_SCHEME` — see the command help and the message parameters.
- `W_CANONICAL_INVALID` — see the command help and the message parameters.
- `W_CONFIG_WRITE_FAILED` — `project :migrate` could not write the migrated global configuration (`{file}`); the project migration is kept and the command exits 0.
- `W_FORMAT_FAMILY_UNKNOWN` — readable project files of an unknown format family (`{files}` comma-separated paths relative to the project root, `{family}`, `{supported}`); one warning per command and family in text (stderr) and `--json`, never on tab completion or when the command error is already `E_FORMAT_NEWER`. Read-only commands keep going and `project :status`/`:doctor` exit 0; any write or delete of one of those files stops with `E_FORMAT_NEWER` before any effect, and `project :migrate` and `loom :push` still stop. The global configuration keeps its own ignored warning without this code.
- `W_IMPORT_CLEANUP_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_CONFLICT` — see the command help and the message parameters.
- `W_IMPORT_LEGACY_ADAPTER` — a legacy adapter file (or the remaining keys of
  a v0.0.0 `adapters/opencode/opencode.json`, listed in `keys`) was imported as
  context (`path`).
- `W_IMPORT_PERMISSIONS` — imported permissions were written to the layer
  adapter and are already active; review them. `path` is the project-relative
  destination `loom/knowledge/<layer>/adapters/opencode/opencode.json`.
- `W_IMPORT_LINK_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_MCP_DEFAULT` — an imported MCP `${NAME:-default}` value was replaced by `${NAME}`; the default was not saved or shown (`{name}`, `{var}`).
- `W_IMPORT_MCP_FIELD` — an imported MCP server carried unknown fields (dropped), non-common Claude `oauth` fields (omitted), or a Claude `oauth` block dropped as invalid (named `oauth`, except an empty `{}`); only field names are named (`{name}`, `{fields}`).
- `W_IMPORT_MCP_SKIPPED` — an MCP server could not be imported because it uses an unsupported feature (`{name}`, `{field}`); for `cwd` the message suggests the full path in `args` or a variable. No value is shown.
- `W_IMPORT_NOTHING` — see the command help and the message parameters.
- `W_IMPORT_SECRET_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_SKILL_INVALID` — see the command help and the message parameters.
- `W_IMPORT_TOO_LARGE` — a file over 100 MB was skipped (`{path}`).
- `W_LOCAL_EDIT` — see the command help and the message parameters.
- `W_MIGRATE_PENDING` — see the command help and the message parameters.
- `W_PUBLIC_REPO_PRIVATE_LOOM` — see the command help and the message parameters.
- `W_PUSH_SKIPPED` — the scoped push was skipped (`reason`: `no-upstream` or `foreign-commits`); `project :migrate` also names the repository in `repo`.
- `W_PUSH_FAILED` — `project :migrate` could not push a repository (`repo`); the commit is kept and the other repositories continue. Exit code stays 0.
- `W_SKILL_LINK_SKIPPED` — see the command help and the message parameters.
- `W_SKILL_LOCAL_SOURCE` — see the command help and the message parameters.
- `W_SKILL_SCRIPTS` — see the command help and the message parameters.
- `W_STRATEGY_FALLBACK` — see the command help and the message parameters.
- `W_TARGET_EXISTS` — see the command help and the message parameters.
- `W_TARGET_TRACKED` — see the command help and the message parameters.
- `W_TRANSPORT_UNCHANGED` — `project :join` or `repo :fetch` could not convert `{url}` to the requested `{transport}` (`ssh` or `https`) and cloned it as written; see [commands.md](commands.md) for the converted and skipped forms.

- `E_MCP_AMBIGUOUS` — `mcp :remove` without `--knowledge` found the server in several layers (`{name}`, `{layers}`); pass `--knowledge <layer>`.
- `E_MCP_EXISTS` — `mcp :add` found an existing name in the layer, including a case-only difference or a damaged file (`{layer}`, `{name}`, `{path}`); the file is left untouched.
- `E_MCP_FIELD` — `mcp :add` rejected a field or value of a server, naming the server and field without showing the value: unsupported fields (`cwd` suggests the full path in `args` or a variable), `sse`/`ws`, nulls, conflicting or missing fields, malformed `${` references, nested defaults, invalid `oauth`, an invalid definition, or a `server.json` field with a wrong type, invalid npm package/version, unsupported `registryBaseUrl`/`runtimeHint`/`runtimeArguments`, invalid URL/header or an undeclared URL variable.
- `E_MCP_FORM` — the input is not an accepted MCP form: unrecognized input, unknown root key (`{key}`), duplicate key in an object, or the registry API envelope `{"server": ...}`; a `server.json` itself is accepted.
- `E_MCP_INPUT` — the input could not be read or used: missing or non-regular file (`{path}`), over 1 MiB (`{max}`), invalid UTF-8/UTF-16, invalid JSONC, several Markdown blocks without a terminal (`{count}`), unreadable stdin or an invalid block choice. Values containing `{` or a line break are never repeated.
- `E_MCP_NAME` — `mcp :add` needs `--name` for a single unnamed server, `--name` was used with several servers, a `server.json` has no usable derived name (ask for `--name`), or the name is not a safe segment (`{name}`).
- `E_MCP_NOT_REGULAR` — `mcp :remove` refused a link or folder (`{path}`); only regular files are removed and link targets are never touched.
- `E_MCP_SECRET` — `mcp :add` rejected a literal secret in `command`, `args`, `url`, `oauth`, server names, `env` keys or field names (`{server}`, `{field}`); the message never carries the value. It also rejects a sensitive `NAME=value` or `--flag=value` argument with shell separators when the prefix before the first separator is empty, literal or a literal secret (`{server}`, `{field}`, `{reference}`: write the `${NAME}` reference instead), or when the prefix is a reference or `true`/`false`/`none` but the rest carries a literal secret (value/flag detectors, URL credentials, `Bearer <literal>`, `-H`/`--header` line) or any `=` with a literal value (the message says the argument mixes a variable with other literal values and to split it or use references). An argument is preserved whole only when the prefix is non-empty and a reference/`true`/`false`/`none` and the rest has no literal secret and no `=` followed by a non-reference/non-boolean literal; `HasLiteralSecret` follows the same rule. Placeholder markers (`<...>` with safe characters, or known token prefixes plus marker words) in a sensitive position or with token shape are replaced by `${NAME}` before these checks and never written (`W_MCP_PLACEHOLDER`); a `--flag` whose first word is `no` and has more words (`--no-auth`, `--noAuth`) is not sensitive unless its value carries a recognizable token.
- `E_MCP_SCHEMA` — `mcp :add` rejected a `server.json` schema: unsupported or malformed `$schema`, old `2025-07-09` snake_case, a newer version that needs updating Trama, or old snake_case keys without `$schema`; the message names the version and the accepted ones (`{version}`, `{accepted}`).
- `E_MCP_OPTION` — a `server.json` has no `packages`/`remotes`, no usable npm (stdio) package or streamable-http remote (the message names the types found), several usable options without a terminal or with `--json` (the message lists them), or an invalid choice (`{server}`, `{types}`, `{options}`).
- `E_MCP_REVEAL` — `mcp :show --reveal` was rejected: with `--json`, or when standard output is not a real terminal (pipe, file, `/dev/null`, `NUL`); there are two messages (`error.mcp.reveal.json` and `error.mcp.reveal.not_terminal`) and exit code 2. It fails before opening the project, reading files or reading variables, and no output contains a value.
- `E_MCP_UNKNOWN` - `mcp :show`, `mcp :remove`, `mcp :enable` or `mcp :disable` names a server that does not exist.
- `E_CLI_INVALID_VALUE` (with `error.mcp.confirm`) — `mcp :remove` without a terminal refuses; nothing was deleted.
- `E_MIGRATION_MCP_REPOS` - a format-1 MCP definition limits itself to concrete repositories (`{name}`, `{repos}`); create a knowledge layer, move the file to `knowledge/<layer>/mcp/` and repeat `project :migrate`.
- `W_KNOWLEDGE_SKILLS_ALL` - `main` selects every skill with `"*"`. Doctor
  reports it when other layers exist; assigning skills to another layer
  (`knowledge :import --into`, `skill :add --knowledge`, `skill :enable
  --knowledge`, `knowledge :assign`) also warns once without blocking. The
  message ends with `trama skill :segregate --dry-run`.
- `W_KNOWLEDGE_LAYER_SKILLS_ALL` - `skill :segregate` found a layer with `"*"`
  (`knowledge`); it contributes no explicit names and keeps receiving the whole
  pool.
- `W_MCP_EXE_MISSING` - (doctor) the local server command is not in `PATH`.
- `W_MCP_INVALID` - an MCP definition was skipped; see `name`, `path` and
  `reason`. A canonical damaged file reports its relative path
  (`loom/knowledge/<layer>/mcp/<name>.json`), is never a pending migration and
  the commands continue. For an unreadable `opencode.json` (root or adapter),
  `name` and `path` carry its path and the file is omitted, never copied.
- `W_MCP_MIGRATION_PENDING` - a format-1 MCP definition with a concrete `repos` list was not materialized; create a layer, move the file and run `project :migrate` (`name`).
- `W_MCP_OPTION_UNSUPPORTED` - an option is not supported by OpenCode 1.x on an active agent: `oauth.authServerMetadataUrl` is omitted or an `opencode.timeout` object is reduced to one number (`name`, `option`).
- `W_MCP_PLACEHOLDER` — `mcp :add` replaced a placeholder marker with a `${NAME}` reference (`name`, `var`); the value is never shown.
- `W_MCP_SECRET` — a canonical MCP definition carries a literal secret (`name`, `path` = `loom/knowledge/<k>/mcp/<name>.json`); it is omitted without asking trust or writing it, what Trama had written for it is withdrawn, and the winning layer is chosen first (a secret repository layer is not replaced by `main`). Shown in text and `--json` by every command that materializes, `mcp :list` and `project :doctor`, even if the server does not reach an active agent; doctor does not check its variables or executable. The loom file is untouched.
- `W_MCP_ARGS_REF` - `project :migrate` (also `--dry-run`) found a pending MCP definition with a `${` in `args` that does not open a `${NAME}` reference (`name`, `path`). The argument is not shown and migration continues; the migrated definition may be invalid.
- `W_MCP_UNTRUSTED` - a local server was not materialized until the member trusts it.
- `W_MCP_VAR_CLAUDE_EMPTY` — `mcp :add` added a remote server that references `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK`, `HTTPS_PROXY` or `NPM_TOKEN` in `url` or `headers` (`{name}`, `{var}`); Claude Code reads those variables as empty in some remote cases (examples from its documentation, not exhaustive).
- `W_MCP_VAR_MISSING` - a referenced variable is not defined (`name`, `var`). It is checked at materialization for every server reaching an active agent (presence only, non-blocking, text and `--json`, no duplicates) and reported by `project :doctor` once; the value is never read.
- `W_MCP_VAR_CHARS` - (doctor) a referenced variable contains `$`, braces or `%`, which OpenCode may not expand; the value is examined in memory and never printed, stored or logged.
- `W_ADAPTER_KEY_IGNORED` - an adapter settings file has a top-level key Trama does not read; it is ignored. Adapters may only set permissions.
- `W_ADAPTER_INVALID` - an adapter settings file exists but is not valid JSON; it is ignored (`{agent}`, `{path}`).
- `W_IMPORT_JSONC_INVALID` - an opencode.jsonc could not be read as JSONC; it was not imported.
- `W_RELOCATE_MISSING_CLONE` - `loom :relocate` skipped repositories without a clone; run `repo :fetch` and repeat.
