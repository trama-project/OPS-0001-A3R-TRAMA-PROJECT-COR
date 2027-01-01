# JSON output

`--json` is a global flag (before the subject). The whole command output is one
JSON object on stdout and nothing on stderr, except panics. It implies
`--offcolor`, no tables and no prompts: questions behave as if there were no
terminal. Exit codes are unchanged.

```json
{"schema":1,"ok":true,"command":"repo :list","data":[...],"warnings":[]}
```

On failure:

```json
{"schema":1,"ok":false,"command":"repo :add","error":{"code":"E_URL_INVALID","message":"..."},"warnings":[]}
```

A usage error (exit 2) is also JSON; `command` is empty when it could not be
read. `--help --json` is `E_CLI_FLAG_CONFLICT`. `--version --json` returns
`version`, `commit`, `date`, `go`, `os` and `arch`.

`data` per command (fields in `snake_case`; paths use `/`):

Formats are family plus version. Trama 2.0 writes and displays the current
family and version, `"format": "cherenkov-1"`, in all seven file types. The
historic numeric formats stay numbers on disk (`2`, `1`) when reading old files
and are displayed as text `-1`, `-2`; a named family is written and displayed as
`<family>-<version>` (for example `cherenkov-1`). A format number `<= 0`, `null`
or a missing key mean "no format"; any other shape is invalid, including `"1"`
or `"-1"` written as text. A readable file of an unknown family warns
`W_FORMAT_FAMILY_UNKNOWN` (`files`, `family`, `supported`) in `warnings` and is
read; one that cannot be read, any write or delete over it, `project :migrate`
and `loom :push` stop with `E_FORMAT_NEWER`; `cherenkov-2` is also newer
(`error.format.newer`). In `project :migrate --json`, `from` and `to` are strings
such as `"-1"` and `"cherenkov-1"`, and `files[]` may include `kind: "config"`
for the global configuration.


Every list in `data` is `[]` when empty, never `null`, including nested lists.
`mcp :list` always has `os[]` and `knowledge :import` always has `plan[]`.
`warnings` is always present, also on execution errors and usage errors (exit
2), and is `[]` when there are no warnings; errors never include `data`. The
`repos` field of an agent is omitted when the agent covers every repository (or
runs in `project` mode), because `[]` would read as "none"; it is present when
the agent names specific repositories.

| Command | `data` |
|---|---|
| `project :new` | `root`, `loom`, `remote_configured` |
| `project :join` | `root`, `destination`, `loom`, `repos[]` (`name`, `path`, `cloned`, `error`) |
| `project :link` / `:unlink` | `agents`, `entries` |
| `project :status` | `branch`, `dirty`, `repos[]`, `agents[]` |
| `project :doctor` | `link_dir`, `link_file`, `versions[]`, `builtins[]`, `findings[]` |
| `project :builtins` | array of `name`, `version`, `description`, `disabled`, `overridden` |
| `project :builtins --disable/--enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `project :migrate` | `backup`, `files[]` (`kind`, `path`, `from`, `to`; formats as text), `migrated`, `up_to_date`, `agents`, `entries`, `network_pending`, `loom_unpublished` (`loom_unpublished` is always present: true on an up-to-date run when a modified versioned loom format file has a working format newer than `HEAD`; `network_pending` is true on a dry run only when a loom file is pending) |
| `repo :add` / `:remove` | repository fields (`name`, `path`, `branch`, `adopted`, `clone_kept`, `pointer_removed`) |
| `repo :fetch` | array of `name`, `path`, `cloned`, `error` |
| `repo :list` | array of `name`, `url`, `branch`, `clone` |
| `repo :check` | `ok`, `repos[]` with `state` and `loom` |
| `repo :relocate` | `name`, `old_url`, `new_url`, `clone`, `changed` |
| `agent :add` / `:remove` / `:list` | agent fields (`name`, `mode`, `repos`, `declared`, `active`) |
| `skill :add` | `agents`, `entries` |
| `skill :enable` / `:disable` | `skill`, `knowledge`, `enabled`, `changed`, `agents`, `entries` |
| `skill :segregate` | `knowledge`, `skills[]`, `changed`, `removedByRepo[]` (`repo`, `skills[]`) |
| `skill :update` | `id`, `source`, `old_commit`, `new_commit`, `ref`, `changed`, `pinned`, `up_to_date`, `agents`, `entries` |
| `skill :list` | array of `id`, `source`, `ref`, `selected`, `agents` |
| `skill :remove` | `skill` |
| `loom :push` | `changes`, `subject`, `branch`, `remote`, `committed`, `pushed`, `up_to_date` |
| `loom :pull` | `branch`, `updated`, `up_to_date`, `agents`, `entries`, `new_repos`, `removed_repos` |
| `loom :relocate` | `url`, `from`, `repos[]`, `missing[]`, `changed`, `dry_run` |
| `knowledge :import` | `source`, counts, `mcp[]`, `mcp_vars[]`, `cleanup`, `cleanup_commit`, `dry_run`, `plan[]` |
| `knowledge :new` | `name`, `path`, `repos[]`, `skills[]`, `agents`, `entries` (re-materialized) |
| `knowledge :assign` | `repo`, `knowledge`, `agents`, `entries` |
| `knowledge :list` | array of `name`, `path`, `repos[]`, `skills[]`, `commands`, `subagents`, `mcp` |
| `knowledge :remove` | `knowledge`, `files[]`, `removed`, `cancelled`, `agents`, `entries` (with `--json` nothing is deleted) |
| `knowledge :imports` | array of `path`, `kind`, `source`, `imported_at`, `status`, `file` |
| `knowledge :settle` | `path`, `all`, `settled` |
| `mcp :add` | `form`, `schema_version` (for `server.json`), `schema_assumed`, `dry_run`, `servers[]` (`name`, `type`, `layer`, `path`, `other_layers[]`, `winner`, `disabled`, `command_stripped`, `name_derived`, `chosen_option`, `omitted_options[]`, `omitted_optionals[]` with `name`/`used_in[]`/`secret`/`choices[]`, `repeated_args[]`, `definition`), `variables[]` (`name`, `used_in[]`, `defined`, `suggested`, `full_header`, `secret`, `choices[]`, `set_command`), `next_command` |
| `mcp :show` | `name` (empty when no server was requested), `servers[]` (`name`, `layer`, `path`, `valid`, `reason`, `definition`, `systems[]`, `repos[]`, `trusted`, `disabled`, `variables[]` with `name`/`defined`/`set`, `claude`, `opencode` only when a name was requested; definitions keep `${NAME}` and secrets masked with `***`; `--reveal` is rejected with `E_MCP_REVEAL`) |
| `mcp :remove` | `name`, `layer`, `path`, `removed`, `cancelled` (with `--json` it cancels and deletes nothing) |
| `mcp :list` | array of `name`, `layer`, `type`, `os[]`, `repos[]` (effective), `target`, `references[]`, `trusted`, `disabled`, `agents[]` |
| `mcp :disable` / `:enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `config :lang` | `lang`, `origin`, `saved` |

Warnings always have `code`, `params` and a translated `message`. In
`project :migrate`, each push warning (`W_PUSH_SKIPPED` and `W_PUSH_FAILED`)
carries the repository name in `params.repo`; they also appear on an up-to-date
run that retries unpushed pointer migration commits (never with
`--dry-run`), and the exit code stays 0. Every list stays an array (`[]`, never
`null`) on success and in `warnings`. MCP materialization warnings
appear in `project :link`, `agent :add`, `mcp :enable`/`:disable`, `loom :pull`
and the other commands that reuse the MCP plan: `W_MCP_VAR_MISSING` (`name`,
`var`), `W_MCP_OPTION_UNSUPPORTED` (`name`, `option`) and `W_MCP_SECRET`
(`name`, `path`), without duplicates.
`project :migrate` includes `W_MCP_ARGS_REF` (`name`, `path`) in `warnings`
also with `--dry-run`. `knowledge :import` includes `W_IMPORT_MCP_DEFAULT`
(`name`, `var`), `W_IMPORT_MCP_FIELD` (`name`, `fields`) and
`W_IMPORT_MCP_SKIPPED` (`name`, `field`). `mcp :add` includes
`W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) and `W_MCP_PLACEHOLDER` (`name`,
`var`) in `warnings`; no warning parameter or
message ever carries an environment value, an imported literal or a secret.
`W_FORMAT_FAMILY_UNKNOWN` carries `files` (comma-separated paths relative to the
project root), `family` and `supported`; it appears once per command and family,
not on tab completion and not when the command fails with `E_FORMAT_NEWER`.
`project :join` and `repo :fetch` include `W_TRANSPORT_UNCHANGED` (`url`,
`transport`) in `warnings` for each distinct URL that could not be converted to
the requested transport; existing clones produce no warning. The schema number
is 1 and will only change with a new major version.
