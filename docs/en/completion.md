# Tab completion and detailed help

Trama completes subjects, `:actions`, modifiers, enumerated values and the names
of your project's repos, skills, layers, agents, MCP servers, builtins and
languages. Paths use the native completion of your shell.

## Load completion in your shell

Installing Trama does not enable completion: the installer only puts `trama` on
`PATH`. The registration scripts are embedded in the binary; Trama prints them
but never edits your profile. Add the line for your shell once and open a new
terminal.

### PowerShell (5.1 and 7)

Add to your profile (`notepad $PROFILE`). If the folder containing `$PROFILE`
does not exist, create it first:

```powershell
New-Item -ItemType Directory -Force -Path (Split-Path $PROFILE)
notepad $PROFILE
```

To load completion only in the current session:

```powershell
trama config :completion powershell | Out-String | Invoke-Expression
```

To keep it, put that same line in `$PROFILE` (or run
`trama config :completion powershell | Out-File -Append -Encoding utf8 $PROFILE`).

### bash

```bash
eval "$(trama config :completion bash)"
```

Add that line to `~/.bashrc` (Linux) or `~/.bash_profile` (macOS) to keep it. If
the file does not exist, `touch ~/.bashrc` (or `~/.bash_profile`) creates it.

### zsh

```zsh
eval "$(trama config :completion zsh)"
```

Add that line to `~/.zshrc`; if the file does not exist, `touch ~/.zshrc` creates
it. The script uses `compdef` and `_describe`.

### fish

```fish
trama config :completion fish | source
```

Add that line to `~/.config/fish/config.fish`. If the folder is missing, create
it with `mkdir -p ~/.config/fish` (and create `config.fish` if it does not
exist).

## How it works

The script only hands the current command line to a hidden subcommand,
`trama __complete <words…>`. Trama answers from its command table and the local
project state (`.trama/state.json`, `loom.json`, `knowledge.json`, canonical MCP
files and embedded builtins). It never writes, uses the network, runs git or MCP
servers, or reads environment variable values. Outside a project or with damaged
state it still completes the static commands without messages.

- Before the subject: global flags (`--help`, `--version`, `--lang <en|es>`,
  `--colorfull`, `--offcolor`, `--json`).
- After the subject: its `:actions`; after `-`, `--help`.
- After the action: modifiers not written yet (with their values when the
  modifier is `--modifier=<value>` or `--modifier <value>`), or the project
  names for the argument.
- Path arguments and modifiers (for example `project :join --dir`,
  `skill :add --path`, `knowledge :import --from path`) delegate to the shell's
  native file or folder completion.
- Nothing is offered for URLs or free text, after the positional argument, or
  after `--help` or any help alias.

## Windows PowerShell 5.1 limitations

After the fix, these behaviors remain specific to Windows PowerShell 5.1:

- With only `-` or `--` typed, no suggestions appeared, even with the fix. With
  one more character (`--m`) they do appear.
- When Trama has nothing to offer, PowerShell shows paths from the current
  directory instead of an empty list.

## Help aliases and shell expansion

Besides `--help`, Trama accepts `-help`, `--h`, `--?`, `-h`, `-?`, `/h` and `/?`
in the same positions (global, after the subject and after the action). These
aliases exist only for help and are never suggested by completion. Help must be
the last token:

```bash
trama project :join --help
trama project --help
trama --help
```

In bash and zsh, `-?` and `/?` can be expanded by pathname globbing if a file
matches (for example a `-x` file in the current folder or `/a` at the root).
Prefer `--help`, or quote the alias (`'-?'`), when writing it by hand.

## Detailed help

- `trama help` lists the topics: `:layers`, `:mcp`, `:completion` and `:modes`.
  `trama help :<topic>` shows a short guide and points to `docs/en/` (or
  `docs/es/` in Spanish).
- `trama <subject> --help` lists one line per action plus a typical example.
- `trama <subject> :<action> --help` shows the long description, the argument,
  every modifier with its explanation, allowed values and default, two or more
  examples and related commands.

See also [Commands](commands.md) and [Errors and warnings](errors.md).
