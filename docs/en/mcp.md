# MCP servers

Trama shares the **team's** MCP servers the same way it shares instructions and
skills: one definition in the loom, translated for each agent, materialized
outside git. Personal MCP servers stay in each agent's user configuration;
Trama never reads or writes it. Both `local` (stdio) and `remote` (Streamable
HTTP) servers are supported.

Trama never runs an MCP command. It only writes the configuration each agent
expects.

## Canonical file

One file per server: `loom/knowledge/<k>/mcp/<name>.json`. `<name>` is a safe
segment and is also the server name.

```json
{
  "format": 2,
  "type": "local",
  "command": "npx",
  "args": ["-y", "@hovecapital/read-only-postgres-mcp-server"],
  "env": {
    "DB_HOST": "${JLM_DB_DB_HOST}",
    "DB_PASSWORD": "${JLM_DB_DB_PASSWORD}"
  },
  "claude": {},
  "opencode": {}
}
```

A remote server replaces `command`, `args` and `env` with `url` and optional
`headers`.

- `type`: `local` requires `command` and accepts `args` and `env`; `remote`
  requires an `http`/`https` `url` and accepts `headers`. `file://` is rejected.
- The folder is the selection: a file in `knowledge/main/mcp/` reaches every
  repository; a file in `knowledge/<k>/mcp/` reaches only the repositories
  assigned to that layer. Project mode receives only `main`.
  `project :migrate` removes the format-1 `repos` filter when it is missing or
  `["*"]`; a concrete list stops with `E_MIGRATION_MCP_REPOS`.
- `os`: optional list of `windows` and/or `linux`; omit it for every system. An
  unknown value makes the definition invalid. The server is not materialized on
  another system, `mcp :list` shows the column, and the filter is not part of the
  trust hash.
- `${TRAMA_LOOM}`: reserved reference allowed only in `command` and `args`; it
  resolves to the absolute loom path with native separators when materialized.
  In `env`, `headers` and `url` it is invalid. The trust hash uses the unresolved
  text and the trust prompt shows the resolved command. OpenCode writes it
  resolved, like Claude. `loom :push` accepts it because it is not a literal
  secret.
- `claude` / `opencode`: per-agent overrides, never free-form. `claude` accepts
  only `timeout`; `opencode` accepts only `timeout`, `enabled`/`disabled` and
  `oauth`. Use `enabled` or `disabled`, never both. `oauth` is `false`, `{}` or
  an object whose string values are all `${NAME}` references, except `scope`,
  which may be literal. Any other key or value — including `command`, `args`,
  `env`, `environment`, `url`, `headers` and `type` — makes the definition
  invalid (`W_MCP_INVALID`), so an override can never change the command that is
  trusted, its arguments, its environment or its URL.
- **References only** in `env`, `headers` and URL credentials: exactly
  `${NAME}`, with `NAME` matching `[A-Z_][A-Z0-9_]*`. A literal value, a default
  such as `${NAME:-x}`, unknown fields or a newer `format` make the definition
  invalid; it is skipped with `W_MCP_INVALID` and never fails the command. A
  format-1 file with `repos` missing or `["*"]` is still accepted (the field is
  discarded); a concrete list is skipped with `W_MCP_MIGRATION_PENDING` until you
  create a layer, move the file and run `project :migrate`.

## Translation

| | Claude Code | OpenCode |
|---|---|---|
| File (repo mode) | `.mcp.json` at the repo root | `mcp` in the generated `opencode.json` |
| File (project mode) | `.mcp.json` at the project root | the project's `opencode.json` |
| Local | `command` + `args` + `env` | `type: "local"`, `command` as an array, `environment` |
| Remote | `type: "http"`, `url`, `headers` | `type: "remote"`, `url`, `headers` |
| Reference | `${NAME}` | `{env:NAME}` |
| Schema | — | V2 (`mcp.servers.<name>`) for 2.x and unknown; V1 only for a detected 1.x |
| Enable/disable | — | V2 uses `disabled`; V1 uses `enabled` |
| OAuth keys | — | V2 uses `client_id`/`client_secret`; V1 keeps `clientId`/`clientSecret` |

OpenCode 2.x writes `disabled` (`enabled: false` becomes `disabled: true`); V1
writes `enabled` (`disabled: true` becomes `enabled: false`). In V2, the `oauth`
keys `clientId` and `clientSecret` become `client_id` and `client_secret`; V1
keeps the original names. The remaining `oauth` keys and `scope` are unchanged,
and references stay `{env:NAME}` in both layouts.

On Windows the Claude driver wraps a local command that resolves to `.cmd` or
`.bat` as `command: "cmd"`, `args: ["/c", ...]`; it resolves with `PATHEXT`
without running anything. The OpenCode driver never wraps. The canonical file is
the same on every OS.

Generated files follow the usual rules: recorded in `state.json` with a hash,
excluded from git, never overwriting a tracked or foreign file, and a local edit
is kept with `W_LOCAL_EDIT`.

## Selection and trust

A server reaches a repo when it lives in `knowledge/main/mcp/` or in that
repository's layer, the agent is active,
the member has not disabled it and, for a local server, the member trusts it.
In project mode only the `main` servers are written at
the project root.

The first time a local server would be materialized on a machine, Trama prints
the command, its arguments and the referenced variable names, warns that the
command can read every environment variable of the member and that its output
reaches the model provider, and asks `Trust MCP server <name>? [y/N]` (default
no). The answer is stored as a hash of `type + command + args` **and the
normalized `claude`/`opencode` overrides** in `.trama/state.json`; a changed
command, argument or override asks again. Without a terminal or with `--json`,
an untrusted server is not materialized and `W_MCP_UNTRUSTED` lists it. Remote
servers do not ask.

```powershell
trama mcp :list
trama mcp :disable "posgrados-railway"
trama mcp :enable "posgrados-railway"
```

The opt-out is personal and local; it never goes to the loom.

## Conflicts

If a repo tracks `.mcp.json` or has its own `opencode.json`, Trama does not
touch it: `W_TARGET_TRACKED`, and that agent gets no loom MCP servers in that
repo. Import it with `knowledge :import` and confirm the cleanup if you want to
move it to the loom.

## Import

`knowledge :import --from repo|path` recognizes `.mcp.json` and the `mcp`
section of `opencode.json`/`opencode.jsonc` (V1 and V2). For a v0.0.0 `--from
path` source it also reads, in order after the root files,
`adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` and
`adapters/claude/.mcp.json`; links, oversized files and secret candidates are
skipped as everywhere else. It writes one canonical file per server, converts
**every** literal value of `env` and `headers` (and URL credentials) into
`${<SERVER>_<KEY>}`, keeps existing references, converts `{env:NAME}` to
`${NAME}` and lists the variables it created without their values. A mixed
header such as `Bearer {env:X}` becomes a new reference whose value must contain
the whole header, including `Bearer`; existing references are left untouched.

Duplicate servers in one import are compared in canonical form: an identical
definition already planned in the same import produces no extra write; the same
name with different content becomes a conflict at
`context/imported/<source>/mcp/<name>.json` (then `-2`, `-3`…). Against the
destination layer, identical is `skip-identical` and different is a conflict.
With `--into` a layer, a server identical to the one in `main` is skipped
because the layer already inherits it; a different one is copied to the layer,
which wins (doctor reports `knowledge.shadowed`).

The raw `.mcp.json` is never copied, and the `mcp` section is removed from an
imported `opencode.json`/`opencode.jsonc`. Any unreadable `opencode.json`, at
the root or in an adapter, is omitted and never copied, with `W_MCP_INVALID`
and its full path in `name`; this also applies to `--from repo` and `--as
documents|tools`. `opencode.jsonc` is normalized first (comments and trailing
commas outside strings are removed); if it is not valid JSONC it is skipped
with `W_IMPORT_JSONC_INVALID` and not imported. Legacy v0.0.0
`adapters/opencode/opencode.json` permissions are imported into
`knowledge/<layer>/adapters/opencode/opencode.json` (only `permission`, rule
order preserved, `W_IMPORT_PERMISSIONS`); its other keys go to
`context/imported/` without `mcp` or `permission` (`W_IMPORT_LEGACY_ADAPTER`).

Define the values in your own environment. `project :doctor` reports each
referenced variable as defined or missing (presence only) and whether the local
executable is in `PATH`. For servers that reach OpenCode it also warns
`W_MCP_VAR_CHARS` when a present value contains `$`, `{`, `}` or `%`; the value is
examined in memory and never printed, stored or logged, not even its length. On
Windows, after creating or changing a variable, reopen the agent; in OpenCode
2.x, stop its background service or restart the computer (in the real
validation, OpenCode did not see the variable until the machine was restarted).

## Security

- The loom stores references only. `loom :push` refuses a definition with a
  literal value in `env` or `headers`, or with credentials in a URL
  (`E_LOOM_SECRET_SUSPECT`).
- Trama never executes an MCP command. It reads a variable value only in memory
  for the OpenCode character warning (`W_MCP_VAR_CHARS`) and never prints,
  stores or logs it.
- A local MCP process inherits the whole user environment, so any local server
  of any project can read the secrets of the others. The trust prompt says so;
  see [security.md](security.md).
- The **agent itself** can also read the user variables. In the real validation,
  when the MCP failed, OpenCode used `psql` with the database password taken from
  its environment. Treat the agent's shell as having the same access as the
  member: prefer `permission bash: ask` for the repository and a **read-only**
  database user for each MCP.
- Values containing `$`, `{`, `}` or `%` have not been ruled out as failing in
  OpenCode's `{env:}` substitution. Use alphanumeric passwords (and avoid those
  characters) for the variables a `{env:NAME}` reference expands.

See [commands.md](commands.md) for the full CLI and [troubleshooting.md](troubleshooting.md)
for Windows, `cmd /c` and remote headers.
