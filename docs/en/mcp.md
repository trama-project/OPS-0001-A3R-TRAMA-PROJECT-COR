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
  "format": "cherenkov-1",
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
`headers` and `oauth`. Trama writes the current format, `cherenkov-1`, in every
canonical MCP file; files with the historic numeric formats `1` or `2` are
still read and `project :migrate` upgrades them to `cherenkov-1` in one step.

- `type`: `local` requires `command` and accepts `args` and `env`; `remote`
  requires an `http`/`https` `url` and accepts `headers` and `oauth`. `file://`
  is rejected.
- The folder is the selection: a file in `knowledge/main/mcp/` reaches every
  repository; a file in `knowledge/<k>/mcp/` reaches only the repositories
  assigned to that layer. Project mode receives only `main`.
  `project :migrate` removes the format-1 `repos` filter when it is missing or
  `["*"]`; a concrete list stops with `E_MIGRATION_MCP_REPOS`.
- `os`: optional list of `windows` and/or `linux`; omit it for every system. An
  unknown value makes the definition invalid. The server is not materialized on
  another system, `mcp :list` shows the column, and the filter is not part of the
  trust hash.
- **References**: `NAME` matches `[A-Z_][A-Z0-9_]*`; only `${NAME}` is valid and
  no other text or `${` expression is accepted.
  - `env`: only a complete `${NAME}`.
  - `headers`: exactly `${NAME}` or `Bearer ${NAME}`.
  - `args` and `url`: `${NAME}` in any position and as many times as needed.
    A URL may start with `${NAME}`, followed by nothing, `/`, `?`, `:` or
    `://`; credentials inside a URL still require complete references.
  - `command` is unchanged.
  - `${TRAMA_LOOM}` is reserved and allowed only in `command` and `args`; it
    resolves to the absolute loom path with native separators when
    materialized. In `url`, `env`, `headers` and `oauth` it is invalid. The
    trust hash uses the unresolved text and the trust prompt shows the resolved
    command. OpenCode writes it resolved, like Claude. `loom :push` accepts it
    because it is not a literal secret.
  - `References()` lists every name used in `env`, `headers` (also after
    `Bearer `), `args` and the whole `url`, sorted and unique, never
    `TRAMA_LOOM`.
- `oauth`: optional object at the root, only for `remote` servers, with optional
  fields `clientId` (literal text), `scope` (text), `callbackPort` (integer
  1–65535) and `authServerMetadataUrl` (literal `https://` URL without userinfo
  or a sensitive-named query or fragment parameter carrying a literal value).
  Any other field
  (including `clientSecret`), or `oauth` on a local server, makes the definition
  invalid.
- `claude` / `opencode`: per-agent overrides, never free-form. `claude` accepts
  only `timeout` (number). `opencode` accepts only `timeout`, `enabled`/`disabled`
  and `oauth`. Use `enabled` or `disabled`, never both.
  - `opencode.timeout`: a number or an object with optional `startup`, `catalog`
    and `execution` (positive integers, at least one, no other key).
  - `opencode.oauth`: `false`, `{}` or an object whose string values are all
    `${NAME}` references, except `scope`, which may be literal; `callbackPort`
    may also be an integer, and `authServerMetadataUrl`/`auth_server_metadata_url`
    may be a clean literal `https://` URL (same rule as the common block). It
    replaces the common `oauth` block for OpenCode, including `false` and `{}`.
  - Any other key or value — including `command`, `args`, `env`, `environment`,
    `url`, `headers` and `type` — makes the definition invalid (`W_MCP_INVALID`),
    so an override can never change the command that is trusted, its arguments,
    its environment or its URL.
- **References only** in `env`, `headers` and URL credentials: a literal value,
  an unknown field or a newer `format` makes the definition invalid; it is
  skipped with `W_MCP_INVALID` and never fails the command. A damaged canonical
  file (unreadable or without a valid `format`) is also skipped with
  `W_MCP_INVALID` and its relative path, its materialization is removed, and
  `:link`, `:doctor`, `loom :pull`, `mcp :list` and `project :migrate` continue;
  `loom :push` refuses to commit it if changed, naming its path, and a newer
  `format` still stops with `E_FORMAT_NEWER`. A format-1 file with `repos`
  missing or `["*"]` is still accepted (the field is discarded) and migrated to
  `cherenkov-1`; a concrete list is skipped with `W_MCP_MIGRATION_PENDING` until
  you create a layer, move the file and run `project :migrate`. A format-2 file
  is also migrated to `cherenkov-1`. A newer format such as `cherenkov-2` stops
  with `E_FORMAT_NEWER` (`error.format.newer`). A readable file of an unknown
  family is used and warns `W_FORMAT_FAMILY_UNKNOWN`; an unreadable one stops
  with `E_FORMAT_NEWER` (`error.format.family_unknown`) instead of counting as
  a damaged MCP file, and its materialization is kept.

## Adding, showing and removing servers

Define a server by pasting the block from a README instead of writing JSON by
hand:

```powershell
trama mcp :add
trama mcp :add --file readme.md --name db
trama mcp :add --knowledge backend --dry-run
trama mcp :show db
trama mcp :remove db
trama mcp :remove --knowledge backend db
```

`mcp :add [--file <path>] [--name <name>] [--knowledge <layer>] [--dry-run]`
never takes the block as an argument (an extra argument is
`E_CLI_TOO_MANY_ARGS`). With `--file` it reads a regular file of at most 1 MiB;
without it, stdin. A non-terminal stdin (a pipe, a redirected file, `< /dev/null`
on Linux or `< NUL` on Windows) is read to the end. On a real terminal, Trama
prints how to finish (`Ctrl+D` on Linux, `Ctrl+Z` and Enter on Windows)
and reads only the pasted block. The first non-blank line, trimmed, decides the
mode: if it starts with ```` ``` ````, it reads from that Markdown fence to its
closing fence; if it starts with `{` or `"`, it reads until the braces close
without a trailing comma. Brace mode never stops before at least one `{` has
been seen, and blank lines before that do not end the input. A trailing comma
is judged on the last significant character of the line, ignoring a trailing
`//` or `/* */` comment, so `}, // x` continues until another line closes
without a comma or a blank line ends the input. Any other first line (such as
prose or a shell command, even one containing quotes or braces) reads until the
end of the input, so nothing pasted is left for the shell.

All input is normalized: UTF-8 BOM, UTF-16 LE/BE with BOM (such as
`Out-File` on PowerShell 5.1), CRLF and CR to LF, comments and trailing commas
outside strings. Invalid UTF-8 is rejected. **PowerShell 5.1 converts piped
text to ASCII**: prefer `--file` or pasting so non-ASCII characters survive.
Markdown blocks with `json`, `jsonc` or no language are used; when more than one
block has servers, a terminal lists them by line and names and asks for the
number, while without a terminal or with `--json` it is an error.

Accepted forms, in detection order:

1. A full block with `mcpServers`, `servers`, `mcp` or `mcp.servers`. Any other
   root key besides `$schema` is rejected by name (including `inputs`).
2. A fragment starting with `"` (or a bare `{"name": {...}}` map): the wrapped
   `"mcpServers": {...}` or one or more `"name": {...}` definitions.
3. One unnamed definition with `command` or `url` at the root; pass `--name`.
4. An MCP registry `server.json`: an object without those containers that has
   `packages`, `remotes` or a `$schema` ending in `/server.schema.json`. The
   registry API envelope `{"server": ...}` is not supported and is a form error.
5. Anything else (TOML, a command line, another JSON) is rejected listing the
   accepted forms.

Duplicate keys in any object are rejected. Several servers are added all or
none; `--name` is only valid for a single server and replaces its name. The
name must be a safe segment. Admitted fields are `type`, `command` (string or
array), `args`, `env`, `environment`, `url`, `headers`, `timeout`, `enabled`,
`disabled` and `oauth`. Rejected by server and field, never showing values:
`cwd` (suggesting the full path in `args`, or `${NAME}` if it changes between
people), `headersHelper`, `envFile`, `inputs`, `${input:…}`, `type` `sse` or
`ws`, `ws`/`wss` URLs, unknown fields, `null`, `command` with `url` or neither,
`command` array with `args`, `env` with `environment`, `enabled` with
`disabled`, contradictory `type`, malformed `${` references and nested
defaults. `cmd /c npx|pnpm|yarn` is stored as `npx`/`pnpm`/`yarn` and reported
because Trama already wraps on Windows.

References and defaults:

- `env`: a value that is already `${X}`, `${env:X}` or `{env:X}` is kept as
  `${X}`; any other value (including empty) becomes `${KEY}` (sanitized to
  `[A-Z_][A-Z0-9_]*`). `${SERVER_KEY}` is used instead when another loom
  definition or another server of the block already uses that name, or when
  the key is `PATH`, `HOME`, `USER`, `USERPROFILE`, `APPDATA`, `TEMP`, `TMP`,
  `SHELL` or `LANG`.
- `headers`: `${X}` and `Bearer ${X}` are kept; `Bearer <literal>` becomes
  `Bearer ${SERVER_KEY}`; anything else becomes `${SERVER_KEY}`, and the
  output tells that the variable carries the whole header value.
- `args` and `url` reuse the import conversion (`${env:X}`, `{env:X}`, URL
  credentials and sensitive parameters become references).
- `${VAR:-default}` becomes `${VAR}` and the default is only a suggestion:
  it is shown once if the variable is still referenced and does not look like
  a secret (sensitive variable, key, flag or parameter name, `Authorization`,
  URL credentials or sensitive query, recognizable token, `Bearer`, password
  URL, control characters or more than 200 characters). No default is ever
  saved in the loom.
- Literal secrets are **rejected**, not converted, naming server and field and
  without the value: recognizable tokens (`sk-`, `ghp_`, `gho_`, `ghu_`,
  `ghs_`, `github_pat_`, `glpat-`, `xox[abprs]-`, `AKIA…`, JWT `eyJ….….`), a
  connection string with literal `Password=`/`Pwd=` or a JSON key of a
  sensitive name with a literal value, in `command`, `args`, `url`, `oauth`,
  server names, `env` keys and field names. It also rejects a sensitive flag
  followed by a literal value (even one starting with a single `-`), and a
  sensitive flag or sensitive `NAME=value` inside one string of `command` or
  `args`; a following `--flag`, a `${NAME}` reference and non-secret values are
  accepted. Before writing, Trama checks the final bytes again with the same
  secret detector. `oauth` reuses the import conversion; anything it would omit
  is rejected here too. Error parameters never repeat a value that looks like a
  literal secret.
- **Placeholder markers.** A complete value is a placeholder (case-insensitive)
  when it is `<...>` with only letters, digits, spaces, `-`, `_` and `.` inside
  (at most 60 characters), or a sequence of marker words separated by `-` or
  `_`, optionally after a known token prefix (`sk-`, `ghp_`, `gho_`, `ghu_`,
  `ghs_`, `github_pat_`, `glpat-`, `xox[abprs]-`, `AKIA`). The vocabulary is
  `your`, `my`, `api`, `key`, `apikey`, `token`, `secret`, `password`,
  `access`, `client`, `auth`, `here`, `goes`, `insert`, `replace`, `replaceme`,
  `change`, `changeme`, `me`, `example`, `placeholder` and `xxx` (or more `x`);
  at least one word must mark a placeholder (`your`, `replace`, `replaceme`,
  `change`+`me`, `changeme`, `insert`, `example`, `placeholder`, `here` or
  `xxx…`). `password`, `secret`, `token` or `api-key` alone are not
  placeholders, and a token with any segment outside the vocabulary is still
  rejected. In `mcp :add` (pasted JSON and `server.json`) a placeholder that
  would be rejected or that is in a sensitive position is replaced by
  `${NAME}` before the checks and never written: the name follows the current
  rules (flag, parameter, variable, header) and, without context, is
  `<SERVER>_API_KEY` (`PASSWORD` for a connection-string password), unique in
  the loom. Inside a larger text (connection string, JSON text, `--x=…`, URL
  path or query, `sh -c`) only its span is replaced and the rest is unchanged.
  A placeholder in a non-sensitive position without token shape (`--dir <path>`)
  stays as is. Every replacement emits `W_MCP_PLACEHOLDER` (`name`, `var`) in
  text and `--json`, never the value. In a hand-written canonical file
  placeholders still count as literal secrets for `loom :push`, `:link` and the
  mask.
- **Negated flags.** A `--flag` whose first word is `no` and has more words
  (`--no-auth`, `--no-password`, `--no_token`, `--noAuth`) is not sensitive for
  detection, conversion (`mcp :add`, `server.json`, assignments with separators,
  flags inside `sh -c`), the mask and import. Only flags: variable names,
  headers and URL parameters do not change. A recognizable token in the value is
  still detected (`--no-auth <real token>` is not accepted). A sensitive flag
  followed by a value starting with a single `-` (`--api-key -abc123`) treats it
  as a value; a value starting with `--` remains a flag and a one-letter short
  option (`-v`) is not a value; `mcp :add` applies the same rule.

Registry `server.json` files (`mcp :add` only; `knowledge :import` does not
change):

- **Schema versions.** Accepted: `2025-09-16`, `2025-09-29`, `2025-10-11`,
  `2025-10-17` and `2025-12-11`. Without `$schema` the file is read as
  `2025-12-11` and the output says so. `2025-07-09` (snake_case keys), any
  other version — including `draft` and a later version (update Trama) — and a
  `$schema` that is not `https://static.modelcontextprotocol.io/schemas/<date>/server.schema.json`
  are rejected with `E_MCP_SCHEMA`, naming the version and the accepted ones;
  snake_case keys such as `registry_type` or `environment_variables` without
  `$schema` are rejected as the old format. The reported form is
  `server.json (<version>)`. A `server.json` inside a Markdown block counts as
  a block with a server. Metadata (`description`, `title`, `repository`,
  `icons`, `_meta`, …) is ignored and never printed; the type of every used
  field is validated and `null` is rejected where it is used.
- **Options.** Usable options are npm packages (`registryType: "npm"`) with
  `transport.type: "stdio"` and remotes with `type: "streamable-http"`. `mcpb`,
  `pypi`, `oci`, `nuget`, any other `registryType`, npm with another transport
  and `sse` or other remote types are omitted and listed by type. If none is
  usable, the error names the types found (or says the file has no `packages`
  or `remotes`). With one usable option it is used. With several, a terminal
  lists number, type, package and version or URL host and asks for the number;
  without a terminal or with `--json` the error lists them. Trama never picks
  one silently.
- **Name.** `--name` overrides the name; otherwise the part of `name` after
  `/` is used and the output says it was taken from there. If it is missing or
  not a safe segment, the error asks for `--name` (`E_MCP_NAME`).
- **npm package → `npx`.** `command` is `npx` and `args` is
  `["-y", <runtimeArguments>, "<identifier>@<version>", <packageArguments>]`.
  `identifier` is a valid npm package name with or without scope; it never
  starts with `-` and is not a URL or a path. `version` is required, exact (no
  ranges, no `latest`, only `[0-9A-Za-z.+-]`). `registryBaseUrl` is absent or
  `https://registry.npmjs.org` (with or without a trailing `/`); another is
  rejected. `runtimeHint` is absent or `npx`; another is rejected naming it.
  `runtimeArguments` only accepts `-y`/`--yes` (never duplicated), a positional
  equal to `identifier` or `identifier@version` (not duplicated), and `-p` or
  `--package` with value `identifier` or `identifier@version` followed by a
  fixed positional with the binary name, which produces
  `-y --package <identifier>@<version> <bin>`. Anything else (`-c`,
  `--registry`, another `--package`, …) is rejected because it changes what
  `npx` runs. `fileSha256` is ignored.
- **Remote.** The canonical server is remote with `url` and `headers`; the URL
  uses `http://`, `https://` or starts with a declared `{variable}`, and header
  names must be valid and unique (case-insensitive).
- **Variables (`{x}` → `${NAME}`).**
  - `environmentVariables`: each entry becomes `NAME: ${…}` using the same
    rule as a pasted block (`KEY`, or `SERVER_KEY` on a collision or for a
    reserved key). A fixed `value` is only a suggestion.
  - `headers`: `Bearer {x}` becomes `Bearer ${SERVER_X}` and `{x}` becomes
    `${SERVER_X}`. Everything else (no `value`, a literal or a composite
    template) makes the whole header one variable `${SERVER_HEADER}` with the
    full-header notice, and the template or literal is shown as a suggestion
    only if it does not look like a secret.
  - `args`: an argument with `value` is fixed and always included; each `{x}`
    declared in its `variables` becomes `${SERVER_X}` and an undeclared `{x}`
    stays literal. A positional without `value` becomes
    `${SERVER_<valueHint>}`. A named argument without `value` produces the
    flag and `${SERVER_<flag>}` as two arguments; with `value: ""` it produces
    only the flag. `isRepeated` is included once and reported.
  - `url`: each `{x}` declared in `variables` becomes `${SERVER_X}`; a fixed
    `value` is substituted. An undeclared `{x}` is rejected.
  - `default` and non-canonical `value` are only suggestions and are never
    stored; suggestions are hidden when `isSecret` is true or when the pasted
    block rules consider them secret. `placeholder` and `description` are never
    printed. `choices` are shown next to the variable without control
    characters and at most 200 characters long, hidden when `isSecret`. The
    generated definition goes through the same checks as a pasted block,
    including `HasLiteralSecret` on the final bytes; no message repeats a value
    from the file.
- **Reported variables.** Every `${NAME}` present in the generated definition
  (`env`, `headers`, `args`, `url`) is listed in the variables output (text and
  `--json`) with where it is used and whether it is defined, as for a pasted
  block. A `${x}` template whose `x` is a declared variable produces
  `${SERVER_X}`, not `$${SERVER_X}`.
- **Optional variables.** A variable is optional when `isRequired` is false (or
  absent) and it has no fixed `value` (environment, headers, arguments and URL
  or template variables; an argument with a template is required if it or any
  of its variables is required). On a terminal Trama asks for each one
  (`Include <name>? [y/N]`, showing where it is used and whether it is secret);
  the default is no. Without a terminal or with `--json` it is not included and
  is listed as omitted (`omitted_optionals`, `[]` when empty). An optional URL
  variable used in the URL, or an optional variable of a template that is
  included, is included as `${…}` and not asked because it cannot be removed
  from the middle.
- **Output.** In addition to the pasted-block output, `mcp :add` reports the
  chosen option, omitted options, the derived name, an assumed schema version,
  omitted optionals and repeatable arguments; `--json` includes the same data,
  and `--dry-run` asks the same questions without writing.

**Assignments with shell separators (P26, `mcp :add` only).** If an argument is
`NAME=value` or `--flag=value` of a sensitive name and the value (without a
leading `Bearer `) has spaces, `; & | < >`, a line break, a backtick or `$(`:
the whole argument is preserved only when the text before the first separator
is non-empty and is a reference (or `true`, `false`, `none`) and the rest has
no literal secret — value detector, flag/assignment detector, URL credentials,
a literal `Bearer <token>` or a literal secret in a `-H`/`--header` line — and
no `=` followed by a literal value at all (only references, `true`, `false`,
`none`). Otherwise it is rejected with `E_MCP_SECRET`: an empty or literal
prefix is told to write `${NAME}` instead of the value, while a reference
prefix whose rest mixes literals is told that the argument mixes a variable
with other literal values and to split it or use references; messages name
server and field and never the value. `HasLiteralSecret` follows the same
rule, so a lone empty value (`API_KEY=`) behaves as before. No text is lost
silently. `knowledge :import` is unchanged.

`mcp :add` writes only `loom/knowledge/<layer>/mcp/<name>.json` (current
format, checked with `Parse`), never agent files, `state.json` or trust. The
layer must exist. Links are never followed in `mcp/` or at the destination; an
existing name in the layer (including one that differs only in case or a
damaged file) is `E_MCP_EXISTS` and is left untouched. Creation is exclusive;
if one of several servers fails, only the files created by that run are
removed. The same name in another layer is allowed and the winner is reported.
If the name is disabled on this machine, it says so. Pending migrations block
the command; `--dry-run` does everything except writing and shows the sanitized
definition.

Output reports the detected form, added servers (type, layer, path), and each
variable (name, where used, defined or missing, suggested value). For each
missing variable it prints a command that hides the value while it is typed
and defines it for the current session and new sessions, without Trama ever
running it. On Linux the form comes from `SHELL` (the base name of the login
shell; values other than `zsh` or `fish`, including an empty value, use the
Bash form) and Windows always uses PowerShell. Someone using a different shell
takes their form from this list:

- Linux (Bash):
  `read -rsp 'NAME: ' v && echo && printf 'export NAME=%q\n' "$v" >> ~/.bashrc && export NAME="$v" && unset v`
- Linux (zsh):
  `read -rs 'v?NAME: ' && echo && printf 'export NAME=%q\n' "$v" >> "${ZDOTDIR:-$HOME}/.zshrc" && export NAME="$v" && unset v`
- Linux (fish):
  `read -s -P 'NAME: ' v && set -Ux NAME "$v" && set -e v`
- Windows (PowerShell 5.1 and 7, no `&&`):
  `$v = (New-Object System.Net.NetworkCredential('', (Read-Host 'NAME' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('NAME', $v, 'User'); $env:NAME = $v; Remove-Variable v`

`cmd.exe` cannot hide input; on Windows use PowerShell. PowerShell and fish
show one mask character per typed character; when pasting into the PowerShell
console, check that the complete value was entered.

`mcp :add` warns that the Bash command leaves the value in plain text in
`~/.bashrc`, the zsh command in `.zshrc` (or `$ZDOTDIR/.zshrc`) and the fish
command in fish universal variables (`~/.config/fish/fish_variables`), and that
the agent must be restarted. With no variables it says so. The next command is
`trama project :link`, or `trama agent :add <agent>` when there are no active
agents. `W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) warns that Claude
Code reads `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`,
`AWS_BEARER_TOKEN_BEDROCK`, `HTTPS_PROXY` or `NPM_TOKEN` as empty in a remote
`url` or `headers` (examples from its documentation, not exhaustive).
`W_MCP_PLACEHOLDER` (`name`, `var`) warns that a placeholder marker was
converted to a reference. `--json` returns the same data without prompts; empty
lists are `[]`.

`mcp :show [--main | --knowledge <layer>] [--hide | --reveal] [<name>]` shows
one server or every server. Without a name it lists every knowledge layer,
`main` first and the rest in alphabetical order, with a header per layer;
servers are sorted by name and layers without servers are omitted. `--main` is
`--knowledge main`, and a layer that does not exist is `E_KNOWLEDGE_UNKNOWN`
with a message naming the layer and how to create it, without mentioning a
repository. With a name it shows the layers that hold it inside the filter; if none does it
is `E_MCP_UNKNOWN`. With no results and no name it prints a message and exits
0 (`servers: []` in `--json`); with a filter the message names the layer.
`--main` with `--knowledge` and `--hide` with `--reveal` fail with
`E_CLI_FLAG_CONFLICT` (a boolean written as `=false` does not count). `--hide`
is the default.

Without a name each server shows layer, path, systems, repositories, trust,
personal opt-out, variables and definition, but no translations. With a name it
also shows the Claude Code and OpenCode translations, which keep references as
`:link` writes them. Each variable line is `variable NAME: <state>` with a
fixed, untranslated label: `[DEFINED - SET]`, `[DEFINED - UNSET]` (it exists and
is empty) or `[UNDEFINED - UNSET]`. In the shown definition every `${NAME}` of
those variables is replaced in place (in `env`, `headers`, `args`, `url` and any
other string of the definition) by `NAME <state>`; `${TRAMA_LOOM}` and
references not in the list stay as they are. The substitution is single-pass:
a value containing `${OTHER}` is not expanded again.

`--reveal` shows real values: each `${NAME}` becomes its value, or `NAME
<state>` when it is empty or undefined, and variable lines show the value or the
state. It also removes the `***` mask: the definition and translations come from
the unmasked definition; damaged-file reasons stay masked. The translations
always keep `${NAME}`/`{env:NAME}` references, also with `--reveal`: values and
state labels never replace them, and only literal secrets from the definition
appear unmasked (with Cc/Cf escaped). It is accepted only
on a real terminal: `--json` and a non-terminal stdout (pipe, file, `/dev/null`,
`NUL`) are rejected with `E_MCP_REVEAL` (exit 2) before opening the project,
reading files or reading variables. Control and format characters (Unicode Cc
and Cf, including ESC, DEL, C1 and bidirectional controls) never reach the
terminal raw: variable lines show them escaped (`\n`, `\t`, `\u001b`,
`\u202e`; a non-UTF-8 byte as `\xNN`) and the definition and translations use
JSON escapes while staying valid JSON; `&`, `<` and `>` stay literal. The value
is never stored, written to a file, or shown in errors or warnings. An agent
that creates its own terminal can use `--reveal`, and what it reveals stays in
the console history.

Hidden mode masks with `***` everything in `command`, `args`, `url`, `oauth` and
overrides that `mcp :add` would convert or reject, including query and fragment
parameters in any URL or argument with `?` or `#` (also when it starts with a
`${NAME}` reference), plus the value after a sensitive flag even when it starts
with `-`. `--json` keeps `${NAME}` references and the `***` mask in definitions
and translations, adds `set` to each variable and `name` to each server, and
leaves the top-level `name` empty when no server was requested; without a name
there is no `claude` or `opencode`. A damaged file, an invalid name, a link or
a folder is reported with its name and reason, without content, and does not
stop the list; links are never followed. An unknown name is `E_MCP_UNKNOWN`;
pending migrations behave like `mcp :list`. It never writes anything.
`mcp :list` uses the same mask for its command or URL column (text and
`--json`) and does not list agents for a server omitted for a literal secret.

`mcp :remove <name> [--knowledge <layer>]` removes
`knowledge/<layer>/mcp/<name>.json`. Without `--knowledge` the name must exist
in exactly one layer; several layers give an error asking for `--knowledge`.
Damaged files can also be removed. Only a regular file is removed (`os.Lstat`):
a link or folder is refused. It asks for confirmation on a terminal showing the
path; without a terminal it refuses like `knowledge :remove` (with `--json` it
cancels and deletes nothing). It never touches agent files or `state.json`;
run `trama project :link` afterwards.

## Translation

| | Claude Code | OpenCode |
|---|---|---|
| File (repo mode) | `.mcp.json` at the repo root | `mcp` in the generated `opencode.json` |
| File (project mode) | `.mcp.json` at the project root | the project's `opencode.json` |
| Local | `command` + `args` + `env` | `type: "local"`, `command` as an array, `environment` |
| Remote | `type: "http"`, `url`, `headers` | `type: "remote"`, `url`, `headers` |
| Reference in `env`, `headers`, `args`, `url` | `${NAME}` | `{env:NAME}` (same name; `Bearer {env:NAME}` in headers) |
| Schema | — | V2 (`mcp.servers.<name>`) for 2.x and unknown; V1 only for a detected 1.x |
| Enable/disable | — | V2 uses `disabled`; V1 uses `enabled` |
| Common `oauth` | `clientId`, `scopes` (from `scope`), `callbackPort`, `authServerMetadataUrl` | V2/unknown: `client_id`, `scope`, `callback_port`, `auth_server_metadata_url`; V1: `clientId`, `scope`, `callbackPort` (omits `authServerMetadataUrl` with `W_MCP_OPTION_UNSUPPORTED`) |
| `opencode.oauth` override | — | Replaces common; V2 translates `clientId`→`client_id`, `clientSecret`→`client_secret`, `callbackPort`→`callback_port`, `redirectUri`→`redirect_uri`, `authServerMetadataUrl`→`auth_server_metadata_url`, while a clean literal `authServerMetadataUrl` stays literal; V1 keeps camelCase and omits `authServerMetadataUrl` with `W_MCP_OPTION_UNSUPPORTED` |
| `opencode.timeout` | — | V2/unknown: object as written; number `n > 0` becomes `{"startup": n, "catalog": n, "execution": n}`, `0` is omitted. V1: number as written; an object uses `catalog`, else `startup`, else `execution`, with `W_MCP_OPTION_UNSUPPORTED` |

OpenCode 2.x and an unknown version write `disabled` (`enabled: false` becomes
`disabled: true`); V1 writes `enabled` (`disabled: true` becomes
`enabled: false`). References are always translated with the same variable name
in `env`, `headers` (including after `Bearer `), `args` and `url`; the variable
value is never written to any generated file. An unassigned variable reaches
Claude Code as the text `${VAR}` and OpenCode as an empty value. Claude Code
reads some credential variables in remote `url`/`headers` as empty in some
cases; check the agent's behavior for the credentials you need.

On Windows the Claude driver wraps a local command that resolves to `.cmd` or
`.bat` as `command: "cmd"`, `args: ["/c", ...]`; it resolves with `PATHEXT`
without running anything. The OpenCode driver never wraps. The canonical file is
the same on every OS.

Generated files follow the usual rules: recorded in `state.json` with a hash,
excluded from git, never overwriting a tracked or foreign file, and a local edit
is kept with `W_LOCAL_EDIT`.

## Warnings at materialization

- `W_MCP_VAR_MISSING` (`name`, `var`): while materializing, once for each
  referenced variable that is not defined in the member's environment on a
  server that reaches an active agent. Only presence is checked
  (`os.LookupEnv`); the value is never read and the warning never blocks. It is
  shown by `project :link` and every command that reuses the MCP plan, in text
  and `--json`, without duplicates. `project :doctor` still reports its
  `W_MCP_VAR_MISSING` finding once.
- `W_MCP_OPTION_UNSUPPORTED` (`name`, `option`): only with an active OpenCode
  agent detected as 1.x, for `oauth.authServerMetadataUrl` (omitted in V1) or
  `opencode.timeout` as an object (reduced to one number in V1).
- `W_MCP_SECRET` (`name`, `path` = `loom/knowledge/<k>/mcp/<name>.json`): a
  canonical definition carries a literal secret. It is treated as unusable: no
  trust is asked, it is not written to `.mcp.json` or `opencode.json`, and what
  Trama had written for it is withdrawn (like `mcp :disable`). The winning
  layer is chosen first: if a repository layer wins and carries a secret, Trama
  does not fall back to `main`. The warning appears in `project :link`,
  `agent :add`, `loom :pull`, `mcp :enable`/`:disable`, `mcp :list` and
  `project :doctor`, even when the server does not reach an active agent, in
  text and `--json`, without the value. `project :doctor` reports the same
  finding and does not check variables or the executable of that server. The
  loom is not modified, and a locally edited agent file is kept with
  `W_LOCAL_EDIT`.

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
servers do not ask. A definition with a literal secret is never trusted,
written or materialized (see `W_MCP_SECRET`); it is omitted after choosing the
winning layer, never replaced by the other layer.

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
skipped as everywhere else. It writes one canonical file per server, never
writes a value into the loom and lists the created variable names without their
values. See [import-and-migration.md](import-and-migration.md) for the full
conversion rules, including unsupported sources and warnings.

- A header `Bearer <value>` (case-insensitive prefix, always written as
  `Bearer `) keeps the prefix: `Bearer ${X}`, `Bearer ${env:X}` and
  `Bearer {env:X}` become `Bearer ${X}`, and `Bearer <literal>` becomes
  `Bearer ${<SERVER>_<KEY>}`. In `env` and `headers`,
  `${env:X}` and `{env:X}` are converted only when they are the whole value or
  the rest after `Bearer `; any other mix is literal and becomes a new
  reference. In `args` and `url`, `${env:X}` and `{env:X}` become `${X}` in
  place. Literal secrets in `args` and in URL query/fragment parameters are
  replaced by references, and the imported definition normally passes the
  `loom :push` secret check. `knowledge :import` does not change otherwise: it
  can still write a definition that `loom :push` and `:link` now reject (for
  example a literal that only the new checks detect, or a name matching `sk-`
  such as `sk-tools`).
- In `args`, a bare `Name: value` argument counts as a header only when `Name`
  matches `^[A-Za-z][A-Za-z0-9-]*$`. `--header X`, `--header=X`, `-H X` and
  `-H=X` are always treated as headers explicitly; any other argument is left
  untouched.
- `oauth` becomes the common block when the server is `remote`, it only
  carries common keys (`scopes` becomes `scope`, snake_case becomes camelCase)
  and their values are valid literals; `clientId` is optional. In an OpenCode
  source, a clean literal `authServerMetadataUrl` stays literal in the
  `opencode.oauth` override used for non-common keys or references, with literal
  `clientId`, `clientSecret` and `redirectUri` turned into references (`false`
  and `{}` included). A Claude `.mcp.json` source never writes
  `opencode.oauth`: non-common fields are omitted with `W_IMPORT_MCP_FIELD`, and
  a block that cannot be a valid common one (local server, invalid value) or is
  empty is dropped with `oauth` named in that warning (an empty object needs no
  warning).
- `timeout` becomes `claude.timeout` or `opencode.timeout`; `enabled`/`disabled`
  become an OpenCode override. Unknown fields are dropped with
  `W_IMPORT_MCP_FIELD` naming only the fields.
- The raw `.mcp.json` is never copied, and the `mcp` section is removed from an
  imported `opencode.json`/`opencode.jsonc`.

Define the values in your own environment. `project :doctor` reports each
referenced variable as defined or missing (presence only) and whether the local
executable is in `PATH`. For servers that reach OpenCode it also warns
`W_MCP_VAR_CHARS` when a present value contains `$`, `{`, `}` or `%`; the value is
examined in memory and never printed, stored or logged, not even its length. On
Windows, after creating or changing a variable, reopen the agent; in OpenCode
2.x, stop its background service or restart the computer (in the real
validation, OpenCode did not see the variable until the machine was restarted).

## Security

- The loom stores references only. `loom :push` refuses a changed MCP file it
  cannot review — invalid JSON, a duplicate key in any object, a non-object
  root, an unknown top-level field, a wrong type in any known field, an
  override key not allowed, or an `oauth` with an unknown field or wrong type —
  with `E_FORMAT_INVALID` naming its relative path and without showing values.
  It refuses literal secrets with `E_LOOM_SECRET_SUSPECT`: literal values or
  keys in `env`/`headers`, URL credentials and recognizable tokens anywhere in
  a URL (including the path), sensitive argument flags (`--name=value`,
  `--name value`, `NAME=value`), single-dash values after a sensitive flag
  (`--api-key -abc123`), `--header`/`-H` headers with sensitive names (separate
  or with `=`; a bare `Name: value` is a header only when `Name` matches
  `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`, literal URL passwords,
  sensitive query or fragment parameters with literal values, tokens,
  connection strings (`Password=`/`Pwd=`) and JSON text with a sensitive key in
  `args`, embedded flags or assignments (including inside `sh -c`) in `args`,
  every detector also applied to `command`, and literal strings or keys of
  `oauth` and the overrides. Empty values, `true`, `false`, `none`, `${NAME}`,
  `Bearer ${NAME}` and values made only of references are not secrets; a
  negated flag (`--no-…`) is not sensitive unless its value carries a
  recognizable token. The same detector is used by `loom :push`, the final
  `mcp :add` check, `:link` and `project :doctor`. The message names the file,
  never the value, and nothing is committed. It does not detect `-k <secret>`,
  a token without a known prefix in a URL path, nor a value starting with `--`
  after a sensitive flag.
- A remote server's `url` and `headers` belong to the loom author: a loom can
  ask for **any** environment variable of the member in those places. Review the
  loom before trusting it; the trust prompt only covers local servers.
- Trama never executes an MCP command. It checks variable presence, except that
  `mcp :show` also checks whether a variable is empty and, with `--reveal` on a
  real terminal, shows its value; it never stores or writes it. The OpenCode
  character warning (`W_MCP_VAR_CHARS`) examines a value in memory and never
  prints, stores or logs it. Missing-variable warnings check presence only.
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
  characters) in the variables an OpenCode reference expands.

Consult [commands.md](commands.md) for the complete CLI and
[troubleshooting.md](troubleshooting.md) for Windows, `cmd /c` and remote
headers.
