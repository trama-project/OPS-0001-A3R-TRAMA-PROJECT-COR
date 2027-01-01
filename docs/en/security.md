# Security

Trama is conservative about writes and execution.

- In a code repository it only writes `.trama-loomref.json` (with a scoped
  commit) and materialized agent files recorded in `.trama/state.json`, plus the
  marked block in `.git/info/exclude`.
- It never overwrites a tracked or unmanaged file, never deletes a local edit and
  never follows a link when removing materializations.
- Commits are scoped (`--only`), never `--no-verify`; pushes are explicit and
  never forced. The push lock only publishes commits with
  `Trama-Generated: true`.
- `knowledge :import` and `skill :add` copy only regular files, skip links and
  secret-like names, and never execute imported scripts. `W_SKILL_SCRIPTS` lists
  them for review.
- MCP definitions in the loom store only `${NAME}` references. `loom :push`
  refuses a changed MCP file it cannot review (invalid JSON, a duplicate key in
  any object, non-object root, unknown top-level field, wrong type in any known
  field, override key not allowed, or `oauth` with an unknown field or wrong
  type) with `E_FORMAT_INVALID` naming its relative path, and refuses literal
  secrets with `E_LOOM_SECRET_SUSPECT`: literal `env`/`headers`, URL
  credentials, sensitive arguments (`--name=value`, `--name value`,
  `NAME=value`), `--header`/`-H` headers with sensitive names (separate or with
  `=`; a bare `Name: value` is a header only when `Name` matches
  `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`, literal URL passwords,
  sensitive query or fragment parameters, and a sensitive
  `authServerMetadataUrl`/`auth_server_metadata_url`. The message never shows the value.
  `knowledge :import` converts every literal it finds in `env`, `headers`,
  `args` and URL query/fragment, never saves a default value, and lists the
  variables it created, never their values.
- A remote server's `url` and `headers` belong to the loom author: a loom can
  ask for **any** environment variable of the member in a remote server's URL
  or headers. Review the loom before trusting it; the trust prompt covers only
  local servers. An unassigned
  variable arrives as `${VAR}` in Claude Code and empty in OpenCode; Claude
  Code reads some credential variables in remote `url`/`headers` as empty in
  some cases.
- `mcp :add` never prints or writes a literal input value except the sanitized
  definition and non-secret suggested defaults; recognizable tokens, connection
  strings with literal `Password=`/`Pwd=` and JSON keys of sensitive names with
  literal values are rejected naming server and field only. Defaults are never
  stored, and the final bytes are checked again before writing. `mcp :show`
  masks everything it would convert or reject with `***` (including the value
  after a sensitive flag even when it starts with `-`) in text and `--json`; an
  invalid file shows only its reason. `mcp :list` and `:link` still show/edit a
  hand-written literal in `args` or the URL query (P24 remains open for them).
  With a registry `server.json`, metadata is ignored and never printed, the
  types of used fields are validated, `value`/`default`/`choices` are only
  non-secret suggestions, secret-looking suggestions are hidden, header values
  that are not simple references become whole-header references, and the final
  definition goes through the same secret checks as a pasted block. No error,
  text, JSON or dry run repeats a value from the file; every `${NAME}` in the
  generated definition is reported as a variable with where it is used. A
  sensitive `NAME=value` or `--flag=value` argument with shell separators is
  preserved whole only when the part before the first separator is non-empty
  and a reference or `true`/`false`/`none`, and the rest has no literal secret
  and no `=` followed by a literal value; an empty or literal prefix is
  rejected saying which `${NAME}` reference to write, and a reference prefix
  with literals in the rest is rejected saying the argument mixes a variable
  with other literal values, without showing the value.
- Trama never runs an MCP command. The first time a local server reaches a
  machine, it shows the command and asks for trust. A local MCP process inherits
  **every** environment variable of the member, and everything it returns reaches
  the model provider; the prompt says so. A remote server runs nothing locally.
- The **agent itself** can also read the user environment. In the real
  validation, when an MCP failed, OpenCode used `psql` with the database password
  from its environment. Prefer `permission bash: ask` in the repository and a
  **read-only** database user for each MCP.
- Values with `$`, `{`, `}` or `%` have not been ruled out as failing in
  OpenCode's `{env:}` substitution; use alphanumeric passwords for the variables
  a `{env:NAME}` reference expands.
- On Windows, after creating or changing a variable, reopen the agent; in
  OpenCode 2.x, stop its background service or restart the computer.
- `tools/` is data: Trama never runs anything from it.
- The only network operations are git `clone`, `fetch`, `ls-remote` and `push`,
  and the installers' HTTPS downloads verified with SHA-256.
- Report vulnerabilities privately through GitHub Security Advisories; see
  `SECURITY.md`.
