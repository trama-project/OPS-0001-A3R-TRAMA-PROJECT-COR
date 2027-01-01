# Tab completion and detailed help

Trama completes subjects, `:actions`, modifiers, enumerated values and the names
of your project's repos, skills, layers, agents, MCP servers, builtins and
languages. Paths use the native completion of your shell.

## Enable completion during install

The installers `install.ps1` and `install.sh` offer to enable tab completion
before downloading anything. Only the installer may edit a shell profile, only
with your consent, and only through a marked block; the `trama` binary still
prints the registration script but never edits profiles or runs a shell.

The question is:

```
Enable tab completion for <shell>? It adds a marked block to <file>. [y/N]
```

- **Yes** adds (or updates) the block between `# >>> trama completion >>>` and
  `# <<< trama completion <<<`. The block calls the installed binary by its
  quoted absolute path, only if it exists, and asks Trama for the current
  registration script on every shell start, so it updates with each version.
  It does not copy the script.
- **No** continues installing and removes Trama's block if it already exists.
  Anything you wrote yourself in the profile is never removed.
- **Enter** keeps the current state: `[y/N]` when there is no block, `[Y/n]`
  when the block already exists. Reinstalling replaces the block and never
  duplicates it. With both PowerShell 5.1 and 7 installed there is a single
  question for the current console that names both profile files; the answer
  applies to the other engine if its environment allows it.
- If only one marker is present, the profile is not modified and the installer
  warns. If the profile already has an active line containing
  `trama config :completion`, no block is added and the installer warns; if you
  pasted the full script (`Register-ArgumentCompleter -Native -CommandName trama`
  or `_trama_complete`), it warns that it may be outdated. A no tells you which
  manual line to remove but never deletes it.
- Existing bytes outside the block are preserved byte for byte, including
  encoding (UTF-8 with or without BOM, UTF-16 on Windows), line endings and
  permissions. A symlink is written through, never replaced. A profile that
  only contained the block stays as an existing empty file. A temporary backup
  is kept on a write failure and its path is shown; the installer only says the
  profile was restored when restoration succeeded. On Linux, if the backup
  cannot be made, nothing is written.

### Non-interactive installs

Use `TRAMA_COMPLETION=yes|no|ask` (default `ask`; any other value is an error):

- `yes` applies the same checks as an interactive yes and stops on a blocking
  condition.
- `no` means answering no.
- `ask` without a terminal or with `CI` defined does not ask and does not touch
  the profile; it prints how to load completion manually or how to rerun with
  `TRAMA_COMPLETION=yes`.

The resolved Trama version (from `TRAMA_VERSION`, or from the release table when
`TRAMA_FAMILY` or `TRAMA_FORMATS` is set) decides this: older than 1.5.0 does
not offer completion; 1.5.0 and 1.5.1 warn that Tab has known bugs. The version
and format pins are validated and resolved before asking, downloading or
writing anything; see [Getting started](getting-started.md) for the variables
and the release table.

### What can stop the installer

If a check fails, nothing is installed or changed: no binary, no `PATH`, no
profile. The message has four parts, one per line: what prevents it, that
nothing changed, the exact command alone on its own line (with its effect) when
one exists, and how to continue (fix it and repeat the installer, or install
without completion by answering no or with `TRAMA_COMPLETION=no`). If querying
a PowerShell engine or its profile path fails, the installer only stops when
you accepted completion; otherwise it warns and continues installing.

On Windows the installer configures the PowerShell running it (5.1 or 7) and
also the other engine if installed; a block in an engine you do not use is only
a warning. It stops for: `Restricted`/`AllSigned` in `CurrentUser`/`LocalMachine`
or the default `Restricted` (shows `Set-ExecutionPolicy -Scope CurrentUser
-ExecutionPolicy RemoteSigned`, which allows local scripts and profiles for your
user); group policy (`MachinePolicy`/`UserPolicy`) or a restricted language
mode (AppLocker/WDAC; no command, ask your administrator); a profile on a
network/UNC path; an existing profile marked as downloaded from the Internet
with `RemoteSigned` (shows `Unblock-File`); or a profile/folder that is
read-only, not writable or protected by Controlled Folder Access. `Process`
policy (`-ExecutionPolicy Bypass`) is ignored because it only affects the
installer session. `cmd` has no programmable completion, so the PowerShell that
runs the installer is configured.

On Linux the shell comes from `$SHELL` (fallback `getent passwd`). `bash` edits
`~/.bashrc`; `zsh` gets `ZDOTDIR` from `zsh -c` when zsh is installed (so a
non-exported value in `~/.zshenv` is honored, falling back to the environment
and `$HOME`), edits its `.zshrc` and loads `compinit -i` only when `compdef` is
missing (so Oh My Zsh and existing `compinit` are not duplicated); `fish` uses
`${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/trama.fish` (an existing file
without Trama's marker is left untouched with a warning); other shells continue
without completion and warn. With `curl … | sh` the question is read from
`/dev/tty`; if it cannot be opened the install is non-interactive. It stops for:
`rc` file/folder not writable or owned by another user (shows the owner and
exact `chown`/`chmod` command, never runs it); when the `rc` file already exists
only the file's owner, permission and read-only filesystem are checked (an
unwritable parent folder for a dotfiles symlink is fine), and the folder is
checked only when it must be created; immutable (`chattr +i`), a link to
`/nix/store` (Nix/Home Manager; an ordinary editable profile on NixOS is not
blocked), or a read-only filesystem (shows the line for your configuration
manager); `sudo` (`SUDO_USER` with uid 0; repeat without `sudo`; real root in a
container continues); and an install folder on a `noexec` filesystem (detected
with Trama's own temporary script; it suggests a different example folder with
a `curl … | sh` command that sets `TRAMA_INSTALL_DIR`, and says the folder must
allow execution and be on `PATH`). These checks belong to tab completion; the
`PATH` block below does not block the installation.

When the install folder is not in `PATH`, the installer handles it after
installing the binary, independently of `TRAMA_COMPLETION` and without asking.
With the default folder (`TRAMA_INSTALL_DIR` unset) it adds a marked block
between `# >>> trama path >>>` and `# <<< trama path <<<` at the end of the
profile: `export PATH="$HOME/.local/bin:$PATH"` in `~/.bashrc` or the same
`.zshrc` used for completion, and
`set -gx PATH "$HOME/.local/bin" $PATH` in
`${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/trama-path.fish`. It never adds
it twice: an existing block is left untouched, and an active profile line that
already puts `.local/bin` in `PATH` (including `fish_add_path`) skips the block.
It reuses the safe profile write (backup, restoration, links, CRLF) and then
prints `source <profile> && which trama && trama --help`. Incomplete markers, a
profile that is not writable or belongs to another user, a link to
`/nix/store`, an immutable profile, `sudo` or an unsupported shell do not block
the installation: the installer warns and shows the command to run instead.
With `TRAMA_INSTALL_DIR` set it never edits the profile and prints the command
to add that absolute folder instead:
`echo 'export PATH="<dir>:$PATH"' >> ~/.bashrc && source ~/.bashrc && which trama && trama --help`
(or `.zshrc` for zsh, `fish_add_path` for fish). `--uninstall` keeps the PATH
block and says so, because `~/.local/bin` is shared with other programs.
Bash also warns when the login profile (`~/.bash_profile`, `~/.bash_login` or
`~/.profile`) does not mention `~/.bashrc`.

On Windows the default folder still goes into the user PATH as before. With
`TRAMA_INSTALL_DIR`, if the folder is not in the user PATH, the installer prints
(without running it) a PowerShell 5.1 command that adds it without duplicates
and without expanding variables already in `PATH`
(`DoNotExpandEnvironmentNames`, `ExpandString`).

SELinux, AppArmor or fapolicyd cannot be detected without running the binary:
the block sends errors to `/dev/null` so it does not print errors on every
terminal, but if execution is blocked completion will not load. WSL is a
separate environment: install Trama there too.

## Load completion manually

If you answered no, use an old Trama, or want to load completion only for a
session, use the embedded scripts directly:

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

Add that line to `~/.bashrc` to keep it. If the file does not exist,
`touch ~/.bashrc` creates it.

### zsh

```zsh
eval "$(trama config :completion zsh)"
```

Add that line to `~/.zshrc`; if the file does not exist, `touch ~/.zshrc` creates
it. The script uses `compdef` and `_describe`; run `autoload -Uz compinit &&
compinit -i` first if your zsh configuration does not load `compinit`.

### fish

```fish
trama config :completion fish | source
```

Add that line to `~/.config/fish/config.fish` (or let the installer create
`~/.config/fish/conf.d/trama.fish`). If the folder is missing, create it with
`mkdir -p ~/.config/fish`.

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
