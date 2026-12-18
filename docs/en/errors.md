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
- `E_CLI_FLAG_CONFLICT` — see the command help and the message parameters.
- `E_CLI_INVALID_VALUE` — see the command help and the message parameters.
- `E_CLI_MISSING_ACTION` — see the command help and the message parameters.
- `E_CLI_HELP_TRAILING` — `--help` (or an alias) was followed by more tokens (`{suggestion}`); help must be the last token. Exit 2.
- `E_CLI_MISSING_ARG` — see the command help and the message parameters.
- `E_CLI_MISSING_VALUE` — see the command help and the message parameters.
- `E_CLI_MULTIPLE_ACTIONS` — see the command help and the message parameters.
- `E_CLI_NOT_IMPLEMENTED` — see the command help and the message parameters.
- `E_CLI_TOO_MANY_ARGS` — see the command help and the message parameters.
- `E_CLI_UNKNOWN_ACTION` — unknown action; `{suggestion}` may point to the closest valid action.
- `E_CLI_UNKNOWN_FLAG` — unknown modifier or global flag; a help-flag typo suggests `--help` in `{suggestion}`.
- `E_CLI_UNKNOWN_SUBJECT` — unknown subject; `{suggestion}` may point to the closest valid subject.
- `E_CONFIG_INVALID_LANG` — see the command help and the message parameters.
- `E_CONFIG_NO_DIR` — see the command help and the message parameters.
- `E_CONFIG_UNREADABLE` — see the command help and the message parameters.
- `E_FORMAT_INVALID` — see the command help and the message parameters.
- `E_FORMAT_NEWER` — see the command help and the message parameters.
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
- `E_KNOWLEDGE_UNKNOWN` - a repository names a layer that has no `knowledge/<k>/knowledge.json`.
- `E_LOOM_BEHIND` - see the command help and the message parameters.
- `E_LOOM_DIRTY` — see the command help and the message parameters.
- `E_LOOM_DIVERGED` — see the command help and the message parameters.
- `E_LOOM_NO_REMOTE` — see the command help and the message parameters.
- `E_LOOM_FILE_TOO_LARGE` — `loom :push` found changed files over 100 MB (`{files}`); nothing was committed. Exit 1.
- `E_LOOM_SECRET_SUSPECT` — see the command help and the message parameters.
- `E_MIGRATE_BROKEN` — see the command help and the message parameters.
- `E_MIGRATE_FAILED` — see the command help and the message parameters.
- `E_MIGRATE_MISSING` — see the command help and the message parameters.
- `E_MIGRATE_PENDING` — a writing command found files that need migration (`{files}`); nothing was written. `loom :push` and `loom :pull` are exempt: `loom :push` only warns. Run `trama project :migrate`.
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
- `W_IMPORT_CLEANUP_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_CONFLICT` — see the command help and the message parameters.
- `W_IMPORT_LEGACY_ADAPTER` — a legacy adapter file (or the remaining keys of
  a v0.0.0 `adapters/opencode/opencode.json`, listed in `keys`) was imported as
  context (`path`).
- `W_IMPORT_PERMISSIONS` — imported permissions were written to the layer
  adapter and are already active; review them. `path` is the project-relative
  destination `loom/knowledge/<layer>/adapters/opencode/opencode.json`.
- `W_IMPORT_LINK_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_NOTHING` — see the command help and the message parameters.
- `W_IMPORT_SECRET_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_SKILL_INVALID` — see the command help and the message parameters.
- `W_IMPORT_TOO_LARGE` — a file over 100 MB was skipped (`{path}`).
- `W_LOCAL_EDIT` — see the command help and the message parameters.
- `W_MIGRATE_PENDING` — see the command help and the message parameters.
- `W_PUBLIC_REPO_PRIVATE_LOOM` — see the command help and the message parameters.
- `W_PUSH_SKIPPED` — see the command help and the message parameters.
- `W_SKILL_LINK_SKIPPED` — see the command help and the message parameters.
- `W_SKILL_LOCAL_SOURCE` — see the command help and the message parameters.
- `W_SKILL_SCRIPTS` — see the command help and the message parameters.
- `W_STRATEGY_FALLBACK` — see the command help and the message parameters.
- `W_TARGET_EXISTS` — see the command help and the message parameters.
- `W_TARGET_TRACKED` — see the command help and the message parameters.

- `E_MCP_UNKNOWN` - `mcp :enable` or `mcp :disable` names a server that does not exist.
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
- `W_MCP_INVALID` - an MCP definition was skipped; see `name` and `reason`. For
  an unreadable `opencode.json` (root or adapter), `name` is the full path and
  the file is omitted, never copied.
- `W_MCP_MIGRATION_PENDING` - a format-1 MCP definition with a concrete `repos` list was not materialized; create a layer, move the file and run `project :migrate` (`name`).
- `W_MCP_UNTRUSTED` - a local server was not materialized until the member trusts it.
- `W_MCP_VAR_MISSING` - (doctor) a referenced variable is not defined; the value is never read.
- `W_MCP_VAR_CHARS` - (doctor) a referenced variable contains `$`, braces or `%`, which OpenCode may not expand; the value is examined in memory and never printed, stored or logged.
- `W_ADAPTER_KEY_IGNORED` - an adapter settings file has a top-level key Trama does not read; it is ignored. Adapters may only set permissions.
- `W_ADAPTER_INVALID` - an adapter settings file exists but is not valid JSON; it is ignored (`{agent}`, `{path}`).
- `W_IMPORT_JSONC_INVALID` - an opencode.jsonc could not be read as JSONC; it was not imported.
- `W_RELOCATE_MISSING_CLONE` - `loom :relocate` skipped repositories without a clone; run `repo :fetch` and repeat.
