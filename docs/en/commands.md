# Commands

Global flags go before the subject: `--help`, `--version`, `--lang <en|es>`,
`--colorfull`, `--offcolor`, `--json`. `trama <subject> --help` and
`trama <subject> :<action> --help` show detailed help with examples. `--help`
also accepts the aliases `-help`, `--h`, `--?`, `-h`, `-?`, `/h` and `/?`, and
must be the last token (`E_CLI_HELP_TRAILING`). Tab completion is documented in
[completion.md](completion.md).

Boolean modifiers accept three forms: `--flag`, `--flag=true|false` and
`--flag true|false`. The token after a bare boolean is taken as its value only
when it is exactly `true` or `false`. To pass an argument literally named `true`
or `false` after a bare boolean, use `--`, for example
`knowledge :import --dry-run -- true` or `knowledge :import --dry-run=true true`.

Examples label the shell: **PowerShell** or **bash**.

Trama asks questions only on a real terminal. A pipe, a redirected file,
`< /dev/null` (Linux) or `< NUL` (Windows) counts as no terminal, so questions
take their non-interactive answer and git runs with `GIT_TERMINAL_PROMPT=0`.

A readable project file of an unknown format family (for example `casimir-1`)
warns `W_FORMAT_FAMILY_UNKNOWN` once per command and family and is read; a
command that would write or delete it, `project :migrate` and `loom :push` stop
with `E_FORMAT_NEWER` before any effect, and `project :status`/`:doctor` exit 0.
`cherenkov-2` stops every command, and the global configuration is ignored with
its own warning.

## project

- `project :new <name>` — create a project and its loom. `--loom-remote <url>`.
  ```bash
  trama project :new --loom-remote https://github.com/x/loom demo
  ```
- `project :join <url>` — join an existing loom. `--from loom|repo` (loom),
  `--dir <parent folder>` (`.`), `--transport ssh|https` (none: the URL as
  written); the project is created at `<parent>/<name from loom.json>`.
  ```powershell
  trama project :join https://github.com/x/loom --dir .
  ```
- `project :link` — re-materialize every active agent and remove obsolete Trama files. `--missing ask|fetch|abort`. Generated command, subagent and builtin copies are always rebuilt, even if edited; a git-tracked target is never overwritten.
- `project :unlink` — remove every materialization and keep the agents active.
- `project :status` — offline status of the loom, repos and agents.
- `project :doctor` — diagnostics, agent versions and findings (`materialization.stale` suggests `project :link`).
- `project :migrate` — back up the project files and apply pending format migrations (including the global configuration), commit the migrated pointers and re-materialize the agents. It checks that the loom is clean and not behind `origin` only when a file under `loom/` is pending; with only state, pointers or the global configuration pending it does not inspect the loom. When the project is up to date it still retries unpushed pointer migration commits (never with `--dry-run`) and reminds you to publish the migrated loom when a modified versioned format file has a format newer than `HEAD`. `--dry-run` shows the plan without writing or using the network; `network_pending` is true only when a loom file is pending.
- `project :builtins` — list the commands shipped with Trama.
  `--disable <name>` / `--enable <name>`.

## loom

- `loom :pull` — fast-forward the loom and re-materialize the agents.
- `loom :push` - commit and publish the loom. `--message <text>`.
  Pending migrations are shown as a warning and do not block the push; run
  `project :migrate` afterwards and push again. Refuses changed files over
  100 MB (`E_LOOM_FILE_TOO_LARGE`) and files that look like secrets
  (`E_LOOM_SECRET_SUSPECT`) before committing; remove them or use Git LFS on
  your own. Deleted files do not block the push.
  To write a multiline message, in **bash** or **PowerShell** write
  `--message "`, press Enter, type the lines and close with `"` (the closing
  quote does not have to be on its own line). A blank line after the first line
  keeps the first line as the commit title. In bash and in PowerShell a literal
  `$` requires a `'...'` message, and to write inner quotes over several lines,
  open with `--message '` and close with `'`. In bash a quote inside a `"..."`
  message is written `\"`, or use a `'...'` message with a plain `"` (a `\"`
  inside `'...'` keeps the backslash). In Windows PowerShell 5.1 a quote inside
  the message is written `\"` and works only inside a `'...'` message: a plain
  `"` inside `'...'` is lost silently; PowerShell 7.3 or later passes a plain
  `"` inside `'...'` as is, without a backslash. `cmd.exe` cannot write a
  multiline message: use PowerShell (Trama rejects an unclosed quote on
  `loom :push` with `E_CLI_UNCLOSED_QUOTE`). CRLF and lone CR become LF, leading
  and trailing line breaks are removed, a blank message is rejected with
  `E_CLI_INVALID_VALUE` (`error.cli.message_blank`) before staging, committing
  or pushing, and lines that start with `#` are kept.
  ```bash
  trama loom :push --message "Summary

  Details with \"quotes\""
  ```
  ```powershell
  trama loom :push --message 'Summary

  Details with a literal $'
  ```
- `loom :relocate <url>` - change the loom origin and rewrite every repo pointer; resumable. `--dry-run`, `--from <old-url>` when the origin is already the new URL.

## repo

- `repo :add <url>` — clone a repository and write its pointer. `--name <name>`.
- `repo :fetch` — clone the manifest repositories that are missing.
  `--transport ssh|https` (none: each URL as written). Existing clones are not
  touched and do not produce warnings.
- `repo :remove <name>` — remove the pointer and the manifest entry; the clone is kept.
- `repo :list` — list repositories and their clone state.
- `repo :check` — check each repository's remote pointer.
- `repo :relocate --name <repo> <url>` - change a repository URL in loom.json and its clone origin.

### Choosing SSH or HTTPS when cloning

`--transport ssh|https` in `project :join` and `repo :fetch` chooses the form
of the URL passed to `git clone`; it is not remembered anywhere, and without
the option each URL is cloned as written. With `--transport ssh`,
`https://host[:443]/path` becomes `git@host:path`. With `--transport https`,
`git@host:path`, `ssh://git@host[:22]/path` and `ssh://host[:22]/path` become
`https://host/path` (an `ssh://` URL without a user is converted; HTTPS has no
user). The host and path stay as written, including `.git`. A URL already in
the requested transport is used as written without warning, even with another
port or user.

These cases are cloned as written and warn `W_TRANSPORT_UNCHANGED`: a
non-default port, an SSH user other than `git`, an IPv6 host, a path starting
with `~` (or with `/` in the `git@host:path` form), a path containing `%`, `?`,
`#` or `\`, and any other scheme. Azure DevOps and any host whose SSH path
differs from the HTTPS path are not supported. The converted URL is used only
for `git clone` and stays in the clone's `origin`; `loom.json`, pointers and
`state.json` keep the original URL. A later `repo :add` writes the URL of that
member's loom `origin` into the pointer, as before.

With git configuration, `pushInsteadOf` is safe: with `--transport https` the
clone uses HTTPS and pushes follow the rule, while with `--transport ssh`
everything uses SSH. `url.insteadOf` rewrites even the form chosen with
`--transport`, and like SSH host aliases it is not recommended.

## agent

- `agent :add <agent>` — activate and materialize an agent.
  `--mode repo|project`, `--repos <a,b>|all`, `--missing ask|fetch|abort`.
- `agent :remove <agent>` — deactivate and remove its materializations.
- `agent :list` — declared and active agents.

## skill

- `skill :add <origin>` — add a skill to the pool.
  `--from git|path`, `--path <subfolder>`, `--ref <branch|tag|sha>`,
  `--knowledge <k>` (main).
- `skill :update <id>` - refresh a skill from its recorded origin; a pinned sha stays put, `--ref` moves it.
- `skill :list` — pool, origin, selection and agents.
- `skill :remove <id>` — remove a skill and its materializations.
- `skill :enable <id>` / `skill :disable <id>` — add or remove a skill in one
  knowledge selection. `--knowledge <k>` (main).
- `skill :segregate` — replace `main`'s `"*"` selection with the pool skills no
  layer selects explicitly and re-materialize; reports the new `main` list and
  what each repository stops receiving. `--dry-run` shows the plan without
  writing. An explicit `main` or a single-layer loom is unchanged.

## knowledge

- `knowledge :new <k>` — create an empty layer under `loom/knowledge/<k>/`.
- `knowledge :assign --to <k> <repo>` — assign a repository to a layer;
  `--to main` removes the assignment.
- `knowledge :list` — layers, repositories, skills, commands and MCP.
- `knowledge :remove <k>` — list the files and remove an unused layer after
  confirmation.
- `knowledge :import <source>` — import existing agent knowledge into a layer.
  `--from repo|path`, `--as knowledge|documents|tools`, `--clean ask|yes|no`,
  `--into <k>` (main), `--dry-run`.
- `knowledge :imports` — imported paths pending normalization; `--all` includes
  settled ones.
- `knowledge :settle <path>` — mark one imported path settled; `--all` marks
  every pending one.

## mcp

- `mcp :add` — define a server from a pasted block, `--file` (never as an
  argument) or an MCP registry `server.json`; `--name` for an unnamed,
  renamed or `server.json` derived server, `--knowledge` (main), `--dry-run`.
  With a real terminal and several usable `server.json` options it asks which
  one to use, and asks which optional variables to include (without a terminal
  —for example a pipe, `< /dev/null` or `< NUL`— or with `--json` they are
  omitted and listed). Writes only the canonical file and prints the missing
  variables with a command to define each one.
- `mcp :show [--main | --knowledge <layer>] [--hide | --reveal] [<name>]` —
  without a name, every server grouped by layer (main first, then
  alphabetical, layers without servers omitted); with a name, layer, path,
  canonical definition with secrets masked, systems, repos, trust, opt-out,
  variables with fixed status labels (`[DEFINED - SET]`, `[DEFINED - UNSET]`,
  `[UNDEFINED - UNSET]`) and translations for Claude Code and OpenCode.
  `--main` and `--hide` are the defaults for their pairs; `--reveal` shows
  values only on a real terminal, unmasked translations still keep references,
  and it is rejected with `--json` or a non-terminal stdout (`E_MCP_REVEAL`).
  Never writes anything. Read-only.
- `mcp :remove <name>` — remove the canonical file after confirmation; without
  `--knowledge` it must exist in exactly one layer. Never touches agent files or
  state; run `project :link` afterwards.
- `mcp :list` — team servers, repos, command or URL, references, trust,
  personal opt-out and the agents that receive each one.
- `mcp :disable <name>` — hide a server on this machine and re-materialize.
- `mcp :enable <name>` — show it again; a local server asks for trust first.

## config

- `config :lang [<code>]` - show or set the interface language.
- `config :completion <shell>` - print the tab-completion registration script for
  `powershell`, `bash`, `zsh` or `fish` on stdout.

## help

- `help` - list the help topics.
- `help :layers`, `help :mcp`, `help :completion`, `help :modes` - short
  in-console guides that point to `docs/{en,es}/`.
