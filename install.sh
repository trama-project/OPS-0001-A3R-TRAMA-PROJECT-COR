#!/bin/sh
# Trama installer for Linux. POSIX sh, no admin rights.
set -eu

repo="trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR"
binary="trama"
install_dir="${TRAMA_INSTALL_DIR:-$HOME/.local/bin}"
case "$install_dir" in
  /*) ;;
  *) install_dir="$(pwd)/$install_dir" ;;
esac
download_base="${TRAMA_DOWNLOAD_BASE:-}"
completion_start='# >>> trama completion >>>'
completion_end='# <<< trama completion <<<'
path_start='# >>> trama path >>>'
path_end='# <<< trama path <<<'
completion_mode='ask'
shell_name=''
shell_path=''
shell_supported='no'
profile_file=''
fish_config_file=''
fish_dir=''
eol_cr='no'
resolve_version='latest'
resolve_announcement=''
resolve_from_table='no'
resolve_pinned='no'
version_support='ok'
path_problem=''

release_table="$(cat <<'TRAMA_RELEASE_TABLE'
# >>> trama release table >>>
1.0.0 legacy 1 1 - 1 1 - 1
1.0.1 legacy 1 1 - 1 1 - 1
1.1.0 legacy 1 1 1 1 1 - 1
1.2.0 legacy 1 1 1 1 1 - 1
1.2.1 legacy 1 1 1 1 1 1 1
1.3.1 legacy 2 1 2 1 1 1 1
1.3.2 legacy 2 1 2 1 1 1 1
1.4.0 legacy 2 1 2 1 1 1 1
1.5.0 legacy 2 1 2 1 1 1 1
1.5.1 legacy 2 1 2 1 1 1 1
1.5.2 legacy 2 1 2 1 1 1 1
1.6.0 legacy 2 1 2 1 1 1 1
1.6.1 legacy 2 1 2 1 1 1 1
1.6.2 legacy 2 1 2 1 1 1 1
1.7.0 legacy 2 1 2 1 1 1 1
2.0.0 cherenkov 1 1 1 1 1 1 1
2.1.0 cherenkov 1 1 1 1 1 1 1
# <<< trama release table <<<
TRAMA_RELEASE_TABLE
)"

say() { printf '%s\n' "$*"; }
warn() { printf 'Warning: %s\n' "$*"; }
fail() { printf 'trama install: %s\n' "$*" >&2; exit 1; }

quote_sh() {
  q_val="$1"
  q_out=""
  while :; do
    case "$q_val" in
      *\'*)
        q_before="${q_val%%\'*}"
        q_after="${q_val#*\'}"
        q_out="$q_out$q_before'\\''"
        q_val="$q_after"
        ;;
      *)
        q_out="'$q_out$q_val'"
        break
        ;;
    esac
  done
  printf '%s' "$q_out"
}

quote_fish() {
  fq_val="$1"
  fq_out=""
  while :; do
    case "$fq_val" in
      *\\*)
        fq_before="${fq_val%%\\*}"
        fq_after="${fq_val#*\\}"
        fq_out="$fq_out$fq_before\\\\"
        fq_val="$fq_after"
        ;;
      *\'*)
        fq_before="${fq_val%%\'*}"
        fq_after="${fq_val#*\'}"
        fq_out="$fq_out$fq_before\\'"
        fq_val="$fq_after"
        ;;
      *)
        fq_out="'$fq_out$fq_val'"
        break
        ;;
    esac
  done
  printf '%s' "$fq_out"
}

manual_load_line() {
  case "$shell_name" in
    bash) printf '%s' "eval \"\$(trama config :completion bash)\"" ;;
    zsh) printf '%s' "eval \"\$(trama config :completion zsh)\"" ;;
    fish) printf '%s' 'trama config :completion fish | source' ;;
    *) printf '%s' 'trama config :completion <shell>' ;;
  esac
}

detect_shell() {
  shell_path="${SHELL:-}"
  if [ -z "$shell_path" ]; then
    login_user="${USER:-}"
    if [ -z "$login_user" ]; then
      login_user="$(id -un 2>/dev/null || true)"
    fi
    if [ -n "$login_user" ] && command -v getent >/dev/null 2>&1; then
      shell_path="$(getent passwd "$login_user" 2>/dev/null | cut -d: -f7 || true)"
    fi
  fi
  shell_name="${shell_path##*/}"
  case "$shell_name" in
    bash|zsh|fish) shell_supported='yes' ;;
    *) shell_supported='no' ;;
  esac
}

resolve_profile_path() {
  case "$shell_name" in
    bash)
      profile_file="$HOME/.bashrc"
      ;;
    zsh)
      zsh_zdotdir=''
      if command -v zsh >/dev/null 2>&1; then
        zsh_output="$(zsh -c "print -r -- __TRAMA_ZDOTDIR__\${ZDOTDIR-}__END__" 2>/dev/null || true)"
        zsh_zdotdir="${zsh_output#*__TRAMA_ZDOTDIR__}"
        case "$zsh_zdotdir" in
          *__END__*) zsh_zdotdir="${zsh_zdotdir%%__END__*}" ;;
          *) zsh_zdotdir='' ;;
        esac
      fi
      if [ -n "$zsh_zdotdir" ]; then
        profile_file="$zsh_zdotdir/.zshrc"
      elif [ -n "${ZDOTDIR:-}" ]; then
        profile_file="$ZDOTDIR/.zshrc"
      else
        profile_file="$HOME/.zshrc"
      fi
      ;;
    fish)
      if [ -n "${XDG_CONFIG_HOME:-}" ]; then
        fish_dir="$XDG_CONFIG_HOME/fish"
      else
        fish_dir="$HOME/.config/fish"
      fi
      profile_file="$fish_dir/conf.d/trama.fish"
      fish_config_file="$fish_dir/config.fish"
      ;;
    *)
      profile_file=''
      ;;
  esac
}

find_marker_lines() {
  fm_file="$1"
  fm_start="$2"
  fm_end="$3"
  LC_ALL=C awk -v s="$fm_start" -v e="$fm_end" '
    {
      line = $0
      sub(/\r$/, "", line)
      gsub(/^[ \t]+|[ \t]+$/, "", line)
      if (line == s) {
        if (ns == 0) { start = NR }
        ns++
      } else if (line == e) {
        if (ne == 0) { end = NR }
        ne++
      }
    }
    END {
      if (ns == 0 && ne == 0) {
        print "none 0 0"
      } else if (ns == 1 && ne == 1 && start < end) {
        print "complete " start " " end
      } else {
        print "incomplete 0 0"
      }
    }
  ' "$fm_file"
}

find_block_lines() {
  find_marker_lines "$1" "$completion_start" "$completion_end"
}

find_path_block_lines() {
  find_marker_lines "$1" "$path_start" "$path_end"
}

profile_block_state() {
  pbs_file="$1"
  if [ ! -e "$pbs_file" ] && [ ! -L "$pbs_file" ]; then
    printf 'none'
    return 0
  fi
  if [ ! -r "$pbs_file" ]; then
    printf 'none'
    return 0
  fi
  pbs_info="$(find_block_lines "$pbs_file")"
  printf '%s' "${pbs_info%% *}"
}

manual_completion_info() {
  mci_file="$1"
  mci_start="$2"
  mci_end="$3"
  if [ ! -r "$mci_file" ]; then
    return 0
  fi
  LC_ALL=C awk -v s="$mci_start" -v e="$mci_end" '
    {
      if (s > 0 && NR >= s && NR <= e) { next }
      line = $0
      sub(/\r$/, "", line)
      gsub(/^[ \t]+/, "", line)
      gsub(/[ \t]+$/, "", line)
      if (line == "") { next }
      if (substr(line, 1, 1) == "#") { next }
      if (manual == 0 && line ~ /(^|[^A-Za-z0-9_-])trama(\.exe)?[ \t]+config[ \t]+:completion/) {
        manual = NR
        manual_line = line
      }
      if (pasted == 0 && (line ~ /Register-ArgumentCompleter[ \t]+-Native[ \t]+-CommandName[ \t]+trama/ || index(line, "_trama_complete") > 0 || index(line, "__trama_complete") > 0)) {
        pasted = NR
        pasted_line = line
      }
    }
    END {
      if (manual > 0) { printf "MANUAL %d %s\n", manual, manual_line }
      if (pasted > 0) { printf "PASTED %d %s\n", pasted, pasted_line }
    }
  ' "$mci_file"
}

detect_eol_cr() {
  dec_file="$1"
  eol_cr='no'
  if [ -f "$dec_file" ] && LC_ALL=C awk 'index($0, sprintf("%c", 13)) { found = 1; exit } END { exit !found }' "$dec_file"; then
    eol_cr='yes'
  fi
}

write_line() {
  printf '%s' "$1"
  if [ "$eol_cr" = 'yes' ]; then
    printf '\r\n'
  else
    printf '\n'
  fi
}

build_block() {
  bin_path="$install_dir/$binary"
  case "$shell_name" in
    bash)
      q="$(quote_sh "$bin_path")"
      write_line "$completion_start"
      write_line "if [ -x $q ]; then"
      write_line "    eval \"\$($q config :completion bash 2>/dev/null)\" || true"
      write_line "fi"
      write_line "$completion_end"
      ;;
    zsh)
      q="$(quote_sh "$bin_path")"
      write_line "$completion_start"
      write_line "if [ -x $q ]; then"
      write_line "    if (( ! \$+functions[compdef] )); then"
      write_line "        autoload -Uz compinit && compinit -i"
      write_line "    fi"
      write_line "    eval \"\$($q config :completion zsh 2>/dev/null)\" || true"
      write_line "fi"
      write_line "$completion_end"
      ;;
    fish)
      q="$(quote_fish "$bin_path")"
      write_line "$completion_start"
      write_line "if test -x $q"
      write_line "    $q config :completion fish 2>/dev/null | source"
      write_line "end"
      write_line "$completion_end"
      ;;
  esac
}

write_profile_file() {
  wpf_file="$1"
  wpf_newfile="$2"
  wpf_warning="$3"
  wpf_backup="$(mktemp "${TMPDIR:-/tmp}/trama-profile-XXXXXX")"
  wpf_existed='no'
  if [ -e "$wpf_file" ] || [ -L "$wpf_file" ]; then
    wpf_existed='yes'
    if ! cp -p "$wpf_file" "$wpf_backup" 2>/dev/null; then
      if ! cp "$wpf_file" "$wpf_backup" 2>/dev/null; then
        rm -f "$wpf_newfile" "$wpf_backup" 2>/dev/null || true
        warn "could not back up $wpf_file before writing; the profile was not changed. Add this line manually: $wpf_warning"
        return 1
      fi
    fi
  fi
  wpf_dir="$(dirname -- "$wpf_file")"
  if [ "$wpf_existed" = 'no' ]; then
    if ! mkdir -p "$wpf_dir" 2>/dev/null; then
      rm -f "$wpf_newfile" "$wpf_backup" 2>/dev/null || true
      warn "could not create the folder $wpf_dir; the profile was not changed. Add this line manually: $wpf_warning"
      return 1
    fi
  fi
  if ! cat "$wpf_newfile" > "$wpf_file" 2>/dev/null; then
    rm -f "$wpf_newfile" 2>/dev/null || true
    if [ "$wpf_existed" = 'yes' ]; then
      if cat "$wpf_backup" > "$wpf_file" 2>/dev/null; then
        warn "could not write $wpf_file; the profile was restored from the backup kept at $wpf_backup. Add this line manually: $wpf_warning"
      else
        warn "could not write $wpf_file and could not restore it; the profile was NOT restored. The original content is kept at $wpf_backup. Add this line manually: $wpf_warning"
      fi
    else
      if rm -f "$wpf_file" 2>/dev/null; then
        rm -f "$wpf_backup" 2>/dev/null || true
        warn "could not write $wpf_file; the partial new profile was removed. Add this line manually: $wpf_warning"
      else
        warn "could not write $wpf_file or remove the partial new profile at $wpf_file. Add this line manually: $wpf_warning"
      fi
    fi
    return 1
  fi
  rm -f "$wpf_newfile" "$wpf_backup" 2>/dev/null || true
  return 0
}

path_profile_state() {
  pps_file="$1"
  if [ ! -e "$pps_file" ] && [ ! -L "$pps_file" ]; then
    printf 'none'
    return 0
  fi
  if [ ! -r "$pps_file" ]; then
    printf 'none'
    return 0
  fi
  pps_info="$(find_path_block_lines "$pps_file")"
  printf '%s' "${pps_info%% *}"
}

manual_path_info() {
  mpi_file="$1"
  [ -r "$mpi_file" ] || return 1
  LC_ALL=C awk '
    {
      line = $0
      sub(/\r$/, "", line)
      gsub(/^[ \t]+/, "", line)
      gsub(/[ \t]+$/, "", line)
      if (line == "") next
      if (substr(line, 1, 1) == "#") next
      if (index(line, ".local/bin") > 0 && (line ~ /(^|[^A-Za-z0-9_])PATH([^A-Za-z0-9_]|$)/ || line ~ /fish_add_path/)) {
        found = 1
        exit
      }
    }
    END { exit !found }
  ' "$mpi_file"
}

check_path_profile_target() {
  cppt_file="$1"
  path_problem=''
  cppt_resolved="$cppt_file"
  if [ -L "$cppt_file" ]; then
    cppt_target="$(readlink -f -- "$cppt_file" 2>/dev/null || true)"
    if [ -n "$cppt_target" ]; then
      cppt_resolved="$cppt_target"
    fi
  fi
  case "$cppt_resolved" in
    /nix/store|/nix/store/*)
      path_problem="the profile $cppt_file is managed by Nix or Home Manager (link to /nix/store)."
      return 1
      ;;
  esac
  cppt_uid="$(id -u)"
  cppt_user="$(id -un 2>/dev/null || printf '%s' "$cppt_uid")"
  if [ -e "$cppt_resolved" ]; then
    if command -v lsattr >/dev/null 2>&1; then
      cppt_attrs="$(lsattr -d -- "$cppt_resolved" 2>/dev/null | awk '{ print $1 }' || true)"
      case "$cppt_attrs" in
        *i*)
          path_problem="the profile $cppt_file is immutable (chattr +i)."
          return 1
          ;;
      esac
    fi
    cppt_owner_uid="$(stat -c %u -- "$cppt_resolved" 2>/dev/null || true)"
    cppt_owner_name="$(stat -c %U -- "$cppt_resolved" 2>/dev/null || true)"
    if [ -n "$cppt_owner_uid" ] && [ "$cppt_owner_uid" != "$cppt_uid" ]; then
      path_problem="the profile file $cppt_file is owned by $cppt_owner_name (uid $cppt_owner_uid), not by $cppt_user."
      return 1
    fi
    if [ ! -w "$cppt_resolved" ]; then
      path_problem="the profile file $cppt_file is not writable by $cppt_user."
      return 1
    fi
    if command -v findmnt >/dev/null 2>&1; then
      cppt_opts="$(findmnt -no OPTIONS -T "$cppt_resolved" 2>/dev/null || true)"
      case ",$cppt_opts," in
        *,ro,*)
          path_problem="the filesystem containing the profile $cppt_file is mounted read-only."
          return 1
          ;;
      esac
    fi
    return 0
  fi
  cppt_dir="$cppt_resolved"
  while [ ! -d "$cppt_dir" ]; do
    if [ -e "$cppt_dir" ]; then
      path_problem="the profile path $cppt_file has a file where a folder is expected ($cppt_dir)."
      return 1
    fi
    cppt_parent="$(dirname -- "$cppt_dir")"
    if [ "$cppt_parent" = "$cppt_dir" ]; then
      break
    fi
    cppt_dir="$cppt_parent"
  done
  if [ ! -d "$cppt_dir" ]; then
    path_problem="the folder for the profile $cppt_file cannot be found."
    return 1
  fi
  cppt_dir_owner_uid="$(stat -c %u -- "$cppt_dir" 2>/dev/null || true)"
  cppt_dir_owner_name="$(stat -c %U -- "$cppt_dir" 2>/dev/null || true)"
  if [ -n "$cppt_dir_owner_uid" ] && [ "$cppt_dir_owner_uid" != "$cppt_uid" ]; then
    path_problem="the profile folder $cppt_dir is owned by $cppt_dir_owner_name (uid $cppt_dir_owner_uid), not by $cppt_user."
    return 1
  fi
  if [ ! -w "$cppt_dir" ]; then
    path_problem="the profile folder $cppt_dir is not writable by $cppt_user."
    return 1
  fi
  if command -v findmnt >/dev/null 2>&1; then
    cppt_opts="$(findmnt -no OPTIONS -T "$cppt_dir" 2>/dev/null || true)"
    case ",$cppt_opts," in
      *,ro,*)
        path_problem="the filesystem containing $cppt_dir is mounted read-only."
        return 1
        ;;
    esac
  fi
  cppt_probe="$cppt_dir/.trama-write-probe-$$"
  if ! ( : > "$cppt_probe" ) 2>/dev/null; then
    path_problem="the profile folder $cppt_dir is not writable (read-only filesystem or permissions)."
    return 1
  fi
  rm -f "$cppt_probe" 2>/dev/null || true
  return 0
}

# The printed line is literal profile text: $HOME and $PATH must stay unexpanded.
# shellcheck disable=SC2016
default_path_line() {
  case "$shell_name" in
    fish) printf '%s' 'set -gx PATH "$HOME/.local/bin" $PATH' ;;
    *) printf '%s' 'export PATH="$HOME/.local/bin:$PATH"' ;;
  esac
}

path_target_for_shell() {
  case "$shell_name" in
    bash|zsh) printf '%s' "$profile_file" ;;
    fish)
      if [ -n "$fish_dir" ]; then
        printf '%s' "$fish_dir/conf.d/trama-path.fish"
      elif [ -n "${XDG_CONFIG_HOME:-}" ]; then
        printf '%s' "$XDG_CONFIG_HOME/fish/conf.d/trama-path.fish"
      else
        printf '%s' "$HOME/.config/fish/conf.d/trama-path.fish"
      fi
      ;;
    *) printf '%s' '' ;;
  esac
}

# The written lines are literal profile text: $HOME and $PATH must stay unexpanded.
# shellcheck disable=SC2016
build_path_block() {
  case "$shell_name" in
    bash|zsh)
      write_line "$path_start"
      write_line 'export PATH="$HOME/.local/bin:$PATH"'
      write_line "$path_end"
      ;;
    fish)
      write_line "$path_start"
      write_line 'set -gx PATH "$HOME/.local/bin" $PATH'
      write_line "$path_end"
      ;;
  esac
}

apply_default_path_block() {
  if [ -n "${SUDO_USER:-}" ] && [ "$(id -u)" -eq 0 ]; then
    warn "PATH was not added to the shell profile: the installer was run with sudo (SUDO_USER=$SUDO_USER, uid 0); it would configure the wrong user's profile. Repeat without sudo as $SUDO_USER."
    say "Add it manually to your shell profile: $(default_path_line)"
    return 0
  fi
  if [ "$shell_supported" != 'yes' ]; then
    warn "PATH was not added: shell '$shell_name' is not supported for shell profiles. Supported shells: bash, zsh and fish."
    say "Add it manually to your shell profile: $(default_path_line)"
    return 0
  fi
  apb_target="$(path_target_for_shell)"
  if [ -z "$apb_target" ]; then
    warn "PATH was not added: could not determine the profile file."
    say "Add it manually to your shell profile: $(default_path_line)"
    return 0
  fi
  if ! check_path_profile_target "$apb_target"; then
    warn "PATH was not added to $apb_target automatically: $path_problem"
    say "Add it manually: $(default_path_line)"
    say "Then load it: source $apb_target && which trama && trama --help"
    return 0
  fi
  apb_state='none'
  if [ -e "$apb_target" ] || [ -L "$apb_target" ]; then
    apb_state="$(path_profile_state "$apb_target")"
  fi
  if [ "$apb_state" = 'incomplete' ]; then
    warn "$apb_target has an incomplete Trama PATH block (one marker is missing); the file was not modified. Fix or remove the marker manually."
    say "Add it manually: $(default_path_line)"
    say "Then load it: source $apb_target && which trama && trama --help"
    return 0
  fi
  if [ "$shell_name" = 'fish' ] && { [ -e "$apb_target" ] || [ -L "$apb_target" ]; } && [ "$apb_state" = 'none' ]; then
    warn "$apb_target already exists without a Trama PATH marker; it was left untouched. Add this line manually: $(default_path_line)"
    return 0
  fi
  if [ "$apb_state" = 'complete' ]; then
    say "PATH is already configured in $apb_target"
    say "Load it in the current shell: source $apb_target && which trama && trama --help"
    return 0
  fi
  if manual_path_info "$apb_target"; then
    warn "$apb_target already has an active line that adds .local/bin to PATH; no Trama PATH block was added."
    say "Load it in the current shell: source $apb_target && which trama && trama --help"
    return 0
  fi
  if [ "$shell_name" = 'fish' ] && [ -n "$fish_config_file" ] && [ -r "$fish_config_file" ] && manual_path_info "$fish_config_file"; then
    warn "$fish_config_file already has an active line that adds .local/bin to PATH; no Trama PATH block was added."
    say "Load it in the current shell: source $fish_config_file && which trama && trama --help"
    return 0
  fi
  apb_newfile="$(mktemp "${TMPDIR:-/tmp}/trama-profile-new-XXXXXX")"
  detect_eol_cr "$apb_target"
  apb_block="$(mktemp "${TMPDIR:-/tmp}/trama-profile-block-XXXXXX")"
  build_path_block > "$apb_block"
  if [ -s "$apb_target" ]; then
    cat "$apb_target" > "$apb_newfile"
    if [ "$(tail -c 1 "$apb_target" | wc -l)" -eq 0 ]; then
      if [ "$eol_cr" = 'yes' ]; then
        printf '\r\n' >> "$apb_newfile"
      else
        printf '\n' >> "$apb_newfile"
      fi
    fi
  fi
  cat "$apb_block" >> "$apb_newfile"
  rm -f "$apb_block" 2>/dev/null || true
  apb_line="$(default_path_line)"
  if write_profile_file "$apb_target" "$apb_newfile" "$apb_line"; then
    say "Added $HOME/.local/bin to PATH in $apb_target"
    say "Load it in the current shell: source $apb_target && which trama && trama --help"
  else
    say "Add it manually: $apb_line"
    say "Then load it: source $apb_target && which trama && trama --help"
  fi
}

escape_double_quoted() {
  printf '%s' "$1" | sed 's/[\\"$`]/\\&/g'
}

quote_if_needed() {
  case "$1" in
    *[!A-Za-z0-9_./-]*) quote_sh "$1" ;;
    *) printf '%s' "$1" ;;
  esac
}

quote_fish_if_needed() {
  case "$1" in
    *[!A-Za-z0-9_./-]*) quote_fish "$1" ;;
    *) printf '%s' "$1" ;;
  esac
}

show_custom_path_command() {
  case "$shell_name" in
    bash|zsh)
      scp_dir="$(escape_double_quoted "$install_dir")"
      scp_inner="export PATH=\"$scp_dir:\$PATH\""
      scp_quoted="$(quote_sh "$scp_inner")"
      # Literal ~ is part of the command printed for the user's shell to expand.
      # shellcheck disable=SC2088
      scp_profile='~/.bashrc'
      if [ "$shell_name" = 'zsh' ]; then
        if [ -n "$profile_file" ] && [ "$profile_file" != "$HOME/.zshrc" ]; then
          scp_profile="$(quote_if_needed "$profile_file")"
        else
          # Literal ~ is part of the command printed for the user's shell to expand.
          # shellcheck disable=SC2088
          scp_profile='~/.zshrc'
        fi
      fi
      say "Add Trama to your PATH for future shells:"
      say "  echo $scp_quoted >> $scp_profile && source $scp_profile && which trama && trama --help"
      ;;
    fish)
      scp_dir="$(quote_fish_if_needed "$install_dir")"
      say "Add Trama to your PATH for future shells:"
      say "  fish_add_path $scp_dir"
      ;;
    *)
      warn "shell '$shell_name' is not supported for automatic PATH setup. Add this folder to your PATH manually:"
      scp_dir="$(escape_double_quoted "$install_dir")"
      say "  export PATH=\"$scp_dir:\$PATH\""
      ;;
  esac
}

report_kept_path_block() {
  if [ -n "${TRAMA_INSTALL_DIR:-}" ]; then
    return 0
  fi
  if [ "$shell_supported" != 'yes' ]; then
    return 0
  fi
  rkpb_target="$(path_target_for_shell)"
  if [ -z "$rkpb_target" ]; then
    return 0
  fi
  if [ ! -e "$rkpb_target" ] && [ ! -L "$rkpb_target" ]; then
    return 0
  fi
  if [ "$(path_profile_state "$rkpb_target")" = 'complete' ]; then
    say "Kept the trama PATH block in $rkpb_target (~/.local/bin is shared with other programs)."
  fi
}

block_completion_request() {
  bc_reason="$1"
  bc_command="$2"
  bc_effect="$3"
  bc_msg="Tab completion cannot be enabled: $bc_reason
Nothing was installed or changed: the binary, PATH and profile are untouched."
  if [ -n "$bc_command" ]; then
    bc_msg="$bc_msg
Run this command:
$bc_command"
    if [ -n "$bc_effect" ]; then
      bc_msg="$bc_msg
Effect: $bc_effect"
    fi
  else
    bc_msg="$bc_msg
No command changes this automatically."
  fi
  bc_msg="$bc_msg
To continue, fix the condition and run the installer again, or install without tab completion by answering no (or set TRAMA_COMPLETION=no)."
  fail "$bc_msg"
}

can_prompt() {
  if [ -n "${CI:-}" ]; then
    return 1
  fi
  if [ -t 0 ]; then
    return 0
  fi
  if ( : </dev/tty ) 2>/dev/null; then
    return 0
  fi
  return 1
}

read_prompt_answer() {
  rpa_prompt="$1"
  printf '%s ' "$rpa_prompt" >&2
  rpa_answer=''
  if [ -t 0 ]; then
    IFS= read -r rpa_answer || rpa_answer=''
  else
    IFS= read -r rpa_answer </dev/tty || rpa_answer=''
  fi
  printf '%s' "$rpa_answer"
}

trim_lower() {
  printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | LC_ALL=C awk '{ gsub(/^[ \t\r\n]+/, ""); gsub(/[ \t\r\n]+$/, ""); printf "%s", $0 }'
}

trim_text() {
  printf '%s' "$1" | LC_ALL=C awk '{ gsub(/^[ \t\r\n]+/, ""); gsub(/[ \t\r\n]+$/, ""); printf "%s", $0 }'
}

valid_release_version() {
  printf '%s' "$1" | LC_ALL=C grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'
}

compute_version_support() {
  cvs_version="$1"
  version_support='ok'
  [ "$cvs_version" = 'latest' ] && return 0
  cvs_base="${cvs_version%%-*}"
  cvs_major="${cvs_base%%.*}"
  cvs_rest="${cvs_base#*.}"
  cvs_minor="${cvs_rest%%.*}"
  cvs_patch="${cvs_rest#*.}"
  case "$cvs_major$cvs_minor$cvs_patch" in
    ''|*[!0-9]*) return 0 ;;
  esac
  if [ "$cvs_major" -lt 1 ] || { [ "$cvs_major" -eq 1 ] && [ "$cvs_minor" -lt 5 ]; }; then
    version_support='skip'
  elif [ "$cvs_major" -eq 1 ] && [ "$cvs_minor" -eq 5 ] && { [ "$cvs_patch" -eq 0 ] || [ "$cvs_patch" -eq 1 ]; }; then
    version_support='warn'
  fi
}

check_pin_column() {
  cpc_value="$1"
  cpc_pin="$2"
  if [ -z "$cpc_pin" ]; then
    return 0
  fi
  if [ "$cpc_value" = '-' ]; then
    return 1
  fi
  [ "$cpc_value" = "${cpc_pin#*:}" ]
}

resolve_release_pins() {
  pin_loom=''
  pin_knowledge=''
  pin_mcp=''
  pin_pointer=''
  pin_state=''
  pin_ledger=''
  pin_config=''
  pin_family_seen=''
  resolve_version='latest'
  resolve_announcement=''
  resolve_from_table='no'
  resolve_pinned='no'
  version_support='ok'

  rv_raw="${TRAMA_VERSION:-}"
  rv_trim="$(trim_text "$rv_raw")"
  rv_lower="$(trim_lower "$rv_raw")"
  requested_version=''
  if [ -n "$rv_trim" ] && [ "$rv_lower" != 'latest' ]; then
    rv="$rv_trim"
    case "$rv" in v*|V*) rv="${rv#?}" ;; esac
    if ! valid_release_version "$rv"; then
      fail "invalid TRAMA_VERSION value '$rv_raw' (expected N.N.N with an optional -suffix, with or without a leading v)"
    fi
    resolve_pinned='yes'
    requested_version="$rv"
  fi

  rf_raw="${TRAMA_FAMILY:-}"
  requested_family="$(trim_lower "$rf_raw")"
  case "$requested_family" in
    ''|cherenkov|legacy) ;;
    *) fail "invalid TRAMA_FAMILY value '$rf_raw' (expected cherenkov or legacy)" ;;
  esac

  formats_raw="${TRAMA_FORMATS:-}"
  formats_trim="$(trim_text "$formats_raw")"
  formats_mode='no'
  if [ -n "$formats_trim" ]; then
    formats_mode='yes'
  fi
  if [ "$formats_mode" = 'yes' ]; then
    old_ifs=$IFS
    IFS=','
    set -f
    for r_entry in $formats_raw; do
      r_entry_trim="$(trim_text "$r_entry")"
      [ -n "$r_entry_trim" ] || continue
      case "$r_entry_trim" in
        *=*) ;;
        *) fail "invalid TRAMA_FORMATS entry '$r_entry_trim' (expected type=N, type=-N or type=family-N)" ;;
      esac
      r_type_raw="${r_entry_trim%%=*}"
      r_ver_raw="${r_entry_trim#*=}"
      case "$r_ver_raw" in
        *=*) fail "invalid TRAMA_FORMATS entry '$r_entry_trim' (expected type=N, type=-N or type=family-N)" ;;
      esac
      r_type="$(trim_lower "$r_type_raw")"
      case "$r_type" in
        loom|knowledge|mcp|pointer|state|ledger|config) ;;
        *) fail "invalid TRAMA_FORMATS entry '$r_entry_trim': unknown type '$r_type' (expected loom, knowledge, mcp, pointer, state, ledger or config)" ;;
      esac
      r_ver="$(trim_lower "$r_ver_raw")"
      r_pin_family=''
      r_pin_num=''
      case "$r_ver" in
        -*)
          r_pin_family='legacy'
          r_pin_num="${r_ver#-}"
          ;;
        *-*)
          r_pin_family="${r_ver%%-*}"
          r_pin_num="${r_ver#*-}"
          case "$r_pin_family" in
            cherenkov|legacy) ;;
            *) fail "invalid TRAMA_FORMATS entry '$r_entry_trim': unknown family '$r_pin_family' (expected cherenkov or legacy)" ;;
          esac
          ;;
        *)
          r_pin_num="$r_ver"
          ;;
      esac
      case "$r_pin_num" in
        ''|0*|*[!0-9]*) fail "invalid TRAMA_FORMATS entry '$r_entry_trim' (expected type=N, type=-N or type=family-N)" ;;
      esac
      r_canonical="$r_pin_family:$r_pin_num"
      eval "r_old=\${pin_$r_type}"
      if [ -n "$r_old" ]; then
        if [ "$r_old" != "$r_canonical" ]; then
          fail "TRAMA_FORMATS has conflicting values for $r_type; nothing was installed or changed."
        fi
        continue
      fi
      if [ -n "$r_pin_family" ]; then
        if [ -n "$requested_family" ] && [ "$r_pin_family" != "$requested_family" ]; then
          fail "TRAMA_FORMATS entry '$r_entry_trim' uses family '$r_pin_family' but TRAMA_FAMILY is '$requested_family'; nothing was installed or changed."
        fi
        if [ -n "$pin_family_seen" ] && [ "$r_pin_family" != "$pin_family_seen" ]; then
          fail "TRAMA_FORMATS entries mix families '$pin_family_seen' and '$r_pin_family'; nothing was installed or changed."
        fi
        pin_family_seen="$r_pin_family"
      fi
      eval "pin_$r_type=\$r_canonical"
    done
    IFS=$old_ifs
    set +f
  fi

  if [ -n "$requested_family" ] || [ "$formats_mode" = 'yes' ]; then
    resolve_from_table='yes'
  else
    resolve_from_table='no'
  fi

  selected_row=''
  requested_row=''
  if [ "$resolve_from_table" = 'yes' ]; then
    constraint_family="$requested_family"
    if [ -z "$constraint_family" ] && [ -n "$pin_family_seen" ]; then
      constraint_family="$pin_family_seen"
    fi
    set -f
    while IFS= read -r r_row; do
      case "$r_row" in
        ''|\#*) continue ;;
      esac
      # Word splitting this release table row into its nine columns is intended.
      # shellcheck disable=SC2086
      set -- $r_row
      [ "$#" -eq 9 ] || fail "invalid release table row: $r_row"
      r_row_version="$1"
      r_row_family="$2"
      if [ "$resolve_pinned" = 'yes' ] && [ "$r_row_version" = "$requested_version" ] && [ -z "$requested_row" ]; then
        requested_row="$r_row"
      fi
      if [ "$resolve_pinned" = 'yes' ] && [ "$r_row_version" != "$requested_version" ]; then
        continue
      fi
      if [ -n "$constraint_family" ] && [ "$r_row_family" != "$constraint_family" ]; then
        continue
      fi
      if check_pin_column "$3" "$pin_loom" && check_pin_column "$4" "$pin_knowledge" && check_pin_column "$5" "$pin_mcp" && check_pin_column "$6" "$pin_pointer" && check_pin_column "$7" "$pin_state" && check_pin_column "$8" "$pin_ledger" && check_pin_column "$9" "$pin_config"; then
        selected_row="$r_row"
      fi
    done <<EOF
$release_table
EOF
    set +f
    if [ "$resolve_pinned" = 'yes' ] && [ -z "$requested_row" ]; then
      # Re-scan without the version/family filters to report a version absent from the table.
      set -f
      while IFS= read -r r_row; do
        case "$r_row" in
          ''|\#*) continue ;;
        esac
        # Word splitting this release table row into its nine columns is intended.
        # shellcheck disable=SC2086
        set -- $r_row
        if [ "${1:-}" = "$requested_version" ]; then
          requested_row="$r_row"
          break
        fi
      done <<EOF
$release_table
EOF
      set +f
    fi
    if [ "$resolve_pinned" = 'yes' ] && [ -z "$requested_row" ]; then
      fail "TRAMA_VERSION $requested_version is not in the release table; nothing was installed or changed."
    fi
    if [ "$resolve_pinned" = 'yes' ] && [ -z "$selected_row" ]; then
      # Word splitting this release table row into its nine columns is intended.
      # shellcheck disable=SC2086
      set -- $requested_row
      fail "TRAMA_VERSION $requested_version is in the release table (family $2; loom $3, knowledge $4, mcp $5, pointer $6, state $7, ledger $8, config $9) and does not satisfy the requested pins; nothing was installed or changed."
    fi
    if [ -z "$selected_row" ]; then
      req_parts=''
      if [ -n "$requested_family" ]; then
        req_parts="TRAMA_FAMILY=$requested_family"
      fi
      if [ "$formats_mode" = 'yes' ]; then
        if [ -n "$req_parts" ]; then
          req_parts="$req_parts, TRAMA_FORMATS=$formats_trim"
        else
          req_parts="TRAMA_FORMATS=$formats_trim"
        fi
      fi
      if [ -z "$req_parts" ]; then
        req_parts='no pins'
      fi
      fail "no release satisfies the requested pins ($req_parts); nothing was installed or changed."
    fi
    # Word splitting this release table row into its nine columns is intended.
    # shellcheck disable=SC2086
    set -- $selected_row
    resolve_version="$1"
    resolve_announcement="Selected Trama $1 (family $2): loom $3, knowledge $4, mcp $5, pointer $6, state $7, ledger $8, config $9"
  else
    if [ "$resolve_pinned" = 'yes' ]; then
      resolve_version="$requested_version"
    else
      resolve_version='latest'
    fi
  fi
  compute_version_support "$resolve_version"
}

check_target_managed() {
  ctm_file="$1"
  ctm_resolved="$ctm_file"
  if [ -L "$ctm_file" ]; then
    ctm_target="$(readlink -f -- "$ctm_file" 2>/dev/null || true)"
    if [ -n "$ctm_target" ]; then
      ctm_resolved="$ctm_target"
    fi
  fi
  case "$ctm_resolved" in
    /nix/store|/nix/store/*)
      block_completion_request "the profile $ctm_file is managed by Nix or Home Manager (link to /nix/store)." "$(manual_load_line)" "add this line to your configuration manager; the manager writes the profile on your behalf and Trama never edits managed files."
      ;;
  esac
  ctm_work="$ctm_resolved"
  if [ -e "$ctm_work" ]; then
    if command -v lsattr >/dev/null 2>&1; then
      ctm_attrs="$(lsattr -d -- "$ctm_work" 2>/dev/null | awk '{ print $1 }' || true)"
      case "$ctm_attrs" in
        *i*)
          block_completion_request "the profile $ctm_file is immutable (chattr +i)." "sudo chattr -i \"$ctm_work\"" "removes the immutable attribute so the profile can be edited; review the file first."
          ;;
      esac
    fi
  fi
}

check_target_permissions() {
  ctp_file="$1"
  ctp_resolved="$ctp_file"
  if [ -L "$ctp_file" ]; then
    ctp_target="$(readlink -f -- "$ctp_file" 2>/dev/null || true)"
    if [ -n "$ctp_target" ]; then
      ctp_resolved="$ctp_target"
    fi
  fi
  ctp_uid="$(id -u)"
  ctp_user="$(id -un 2>/dev/null || printf '%s' "$ctp_uid")"
  ctp_group="$(id -gn 2>/dev/null || printf '%s' "$ctp_uid")"
  ctp_dir=''
  if [ -e "$ctp_resolved" ]; then
    ctp_owner_uid="$(stat -c %u -- "$ctp_resolved" 2>/dev/null || true)"
    ctp_owner_name="$(stat -c %U -- "$ctp_resolved" 2>/dev/null || true)"
    if [ -n "$ctp_owner_uid" ] && [ "$ctp_owner_uid" != "$ctp_uid" ]; then
      block_completion_request "the profile file $ctp_file is owned by $ctp_owner_name (uid $ctp_owner_uid), not by $ctp_user." "sudo chown \"$ctp_user:$ctp_group\" \"$ctp_resolved\"" "gives your user ownership of the profile file; it does not change its contents."
    fi
    if [ ! -w "$ctp_resolved" ]; then
      block_completion_request "the profile file $ctp_file is not writable by $ctp_user." "chmod u+w \"$ctp_resolved\"" "adds write permission for the owner on the profile file."
    fi
    if command -v findmnt >/dev/null 2>&1; then
      ctp_opts="$(findmnt -no OPTIONS -T "$ctp_resolved" 2>/dev/null || true)"
      case ",$ctp_opts," in
        *,ro,*)
          block_completion_request "the filesystem containing the profile $ctp_file is mounted read-only." "$(manual_load_line)" "add this line where your configuration is writable; the profile cannot be changed while its filesystem is read-only."
          ;;
      esac
    fi
    return 0
  fi
  ctp_dir="$ctp_resolved"
  while [ ! -d "$ctp_dir" ]; do
    if [ -e "$ctp_dir" ]; then
      block_completion_request "the profile path $ctp_file has a file where a folder is expected ($ctp_dir)." "" ""
    fi
    ctp_parent="$(dirname -- "$ctp_dir")"
    if [ "$ctp_parent" = "$ctp_dir" ]; then
      break
    fi
    ctp_dir="$ctp_parent"
  done
  if [ ! -d "$ctp_dir" ]; then
    block_completion_request "the folder for the profile $ctp_file cannot be found." "" ""
  fi
  ctp_dir_owner_uid="$(stat -c %u -- "$ctp_dir" 2>/dev/null || true)"
  ctp_dir_owner_name="$(stat -c %U -- "$ctp_dir" 2>/dev/null || true)"
  if [ -n "$ctp_dir_owner_uid" ] && [ "$ctp_dir_owner_uid" != "$ctp_uid" ]; then
    block_completion_request "the profile folder $ctp_dir is owned by $ctp_dir_owner_name (uid $ctp_dir_owner_uid), not by $ctp_user." "sudo chown \"$ctp_user:$ctp_group\" \"$ctp_dir\"" "gives your user ownership of the profile folder; it does not change its contents."
  fi
  if [ ! -w "$ctp_dir" ]; then
    block_completion_request "the profile folder $ctp_dir is not writable by $ctp_user." "chmod u+w \"$ctp_dir\"" "adds write permission for the owner on the profile folder."
  fi
  if command -v findmnt >/dev/null 2>&1; then
    ctp_opts="$(findmnt -no OPTIONS -T "$ctp_dir" 2>/dev/null || true)"
    case ",$ctp_opts," in
      *,ro,*)
        block_completion_request "the filesystem containing $ctp_dir is mounted read-only." "$(manual_load_line)" "add this line where your configuration is writable; the profile cannot be changed while its filesystem is read-only."
        ;;
    esac
  fi
  ctp_probe="$ctp_dir/.trama-write-probe-$$"
  if ! ( : > "$ctp_probe" ) 2>/dev/null; then
    block_completion_request "the profile folder $ctp_dir is not writable (read-only filesystem or permissions)." "$(manual_load_line)" "add this line where your configuration is writable; the profile cannot be changed until its folder is writable."
  fi
  rm -f "$ctp_probe" 2>/dev/null || true
}

noexec_suggestion() {
  nes_example="$HOME/bin"
  case "$install_dir" in
    "$HOME/bin"|"$HOME/bin/") nes_example="$HOME/.local/share/trama/bin" ;;
  esac
  case "$install_dir" in
    "$nes_example"|"$nes_example/") nes_example="$HOME/.trama/bin" ;;
  esac
  nes_command="curl -fsSL https://raw.githubusercontent.com/$repo/main/install.sh | TRAMA_INSTALL_DIR=\"$nes_example\" sh"
  nes_effect="installs Trama in $nes_example, which must be a writable folder on a filesystem that allows execution and be on your PATH."
  block_completion_request "the install folder $install_dir is on a filesystem mounted noexec, so Trama could not run." "$nes_command" "$nes_effect"
}

check_noexec_install_dir() {
  cne_dir="$install_dir"
  while [ ! -d "$cne_dir" ]; do
    cne_parent="$(dirname -- "$cne_dir")"
    if [ "$cne_parent" = "$cne_dir" ]; then
      break
    fi
    cne_dir="$cne_parent"
  done
  if [ ! -d "$cne_dir" ]; then
    return 0
  fi
  cne_probe="$cne_dir/.trama-noexec-probe-$$"
  if ( : > "$cne_probe" ) 2>/dev/null; then
    printf '#!/bin/sh\nexit 0\n' > "$cne_probe" 2>/dev/null || true
    chmod +x "$cne_probe" 2>/dev/null || true
    if ! "$cne_probe" >/dev/null 2>&1; then
      rm -f "$cne_probe" 2>/dev/null || true
      noexec_suggestion
    fi
    rm -f "$cne_probe" 2>/dev/null || true
  else
    rm -f "$cne_probe" 2>/dev/null || true
    if command -v findmnt >/dev/null 2>&1; then
      cne_opts="$(findmnt -no OPTIONS -T "$cne_dir" 2>/dev/null || true)"
      case ",$cne_opts," in
        *,noexec,*)
          noexec_suggestion
          ;;
      esac
    fi
  fi
}

install_bash_login_warning() {
  iblw_login=''
  for iblw_candidate in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
    if [ -e "$iblw_candidate" ]; then
      iblw_login="$iblw_candidate"
      break
    fi
  done
  if [ -z "$iblw_login" ]; then
    warn "bash login shells (for example over SSH) do not read ~/.bashrc; create ~/.bash_profile or ~/.profile that sources ~/.bashrc so tab completion loads there."
  elif ! grep -q '\.bashrc' "$iblw_login" 2>/dev/null; then
    warn "$iblw_login does not mention ~/.bashrc; bash login shells (for example over SSH) will not load tab completion. Add a line that sources ~/.bashrc to $iblw_login."
  fi
}

apply_profile_action() {
  apa_action="$1"
  apa_target="$profile_file"
  apa_manual_target="$profile_file"
  if [ "$shell_name" = 'fish' ]; then
    apa_manual_target="$fish_config_file"
  fi
  if [ "$apa_action" = 'enable' ] && [ "$shell_name" = 'fish' ]; then
    if [ -e "$apa_target" ] || [ -L "$apa_target" ]; then
      apa_state="$(profile_block_state "$apa_target")"
      if [ "$apa_state" = 'none' ]; then
        warn "$apa_target already exists without a Trama completion marker; it was left untouched. Add this line manually if you want completion: $(manual_load_line)"
        return 0
      fi
    fi
  fi
  if [ "$apa_action" = 'remove' ]; then
    if [ ! -e "$apa_target" ] && [ ! -L "$apa_target" ]; then
      return 0
    fi
  fi
  apa_info='none 0 0'
  if [ -e "$apa_target" ] || [ -L "$apa_target" ]; then
    apa_info="$(find_block_lines "$apa_target")"
  fi
  apa_state="${apa_info%% *}"
  apa_rest="${apa_info#* }"
  apa_start="${apa_rest%% *}"
  apa_end="${apa_rest#* }"

  if [ "$apa_action" = 'enable' ]; then
    apa_manual_output="$(manual_completion_info "$apa_manual_target" 0 0)"
    if [ -n "$apa_manual_output" ]; then
      case "$apa_manual_output" in
        *'MANUAL '*)
          apa_manual_line="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { sub(/^MANUAL [0-9]+ /, ""); print; exit }')"
          apa_manual_number="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { print $2; exit }')"
          warn "$apa_manual_target already has an active line for tab completion (line $apa_manual_number: $apa_manual_line); no Trama block was added."
          return 0
          ;;
      esac
    fi
  fi

  if [ "$apa_state" = 'incomplete' ]; then
    warn "$apa_target has an incomplete Trama completion block (one marker is missing); the file was not modified. Fix or remove the marker manually."
    return 0
  fi

  if [ "$apa_state" = 'complete' ]; then
    apa_manual_output="$(manual_completion_info "$apa_target" "$apa_start" "$apa_end")"
  else
    apa_manual_output="$(manual_completion_info "$apa_target" 0 0)"
  fi
  case "$apa_manual_output" in
    *'PASTED '*)
      if [ "$apa_action" = 'enable' ]; then
        apa_pasted_line="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { sub(/^PASTED [0-9]+ /, ""); print; exit }')"
        apa_pasted_number="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { print $2; exit }')"
        warn "$apa_target contains a pasted completion script (line $apa_pasted_number: $apa_pasted_line); it may be outdated."
      fi
      ;;
  esac

  if [ "$apa_action" = 'remove' ] && [ "$apa_state" = 'none' ]; then
    case "$apa_manual_output" in
      *'PASTED '*)
        apa_pasted_line="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { sub(/^PASTED [0-9]+ /, ""); print; exit }')"
        apa_pasted_number="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { print $2; exit }')"
        warn "$apa_target has a pasted completion script that Trama did not add; remove it yourself: line $apa_pasted_number: $apa_pasted_line"
        ;;
    esac
    case "$apa_manual_output" in
      *'MANUAL '*)
        apa_manual_line="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { sub(/^MANUAL [0-9]+ /, ""); print; exit }')"
        apa_manual_number="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { print $2; exit }')"
        warn "$apa_manual_target has a manual tab completion line that Trama did not add; remove it yourself: line $apa_manual_number: $apa_manual_line"
        ;;
    esac
    return 0
  fi

  apa_newfile="$(mktemp "${TMPDIR:-/tmp}/trama-profile-new-XXXXXX")"
  detect_eol_cr "$apa_target"
  if [ "$apa_action" = 'enable' ]; then
    apa_block="$(mktemp "${TMPDIR:-/tmp}/trama-profile-block-XXXXXX")"
    build_block > "$apa_block"
    if [ "$apa_state" = 'complete' ]; then
      {
        if [ "$apa_start" -gt 1 ]; then
          head -n "$((apa_start - 1))" "$apa_target"
        fi
        cat "$apa_block"
        tail -n "+$((apa_end + 1))" "$apa_target"
      } > "$apa_newfile"
    else
      if [ -s "$apa_target" ]; then
        cat "$apa_target" > "$apa_newfile"
        if [ "$(tail -c 1 "$apa_target" | wc -l)" -eq 0 ]; then
          if [ "$eol_cr" = 'yes' ]; then
            printf '\r\n' >> "$apa_newfile"
          else
            printf '\n' >> "$apa_newfile"
          fi
        fi
      fi
      cat "$apa_block" >> "$apa_newfile"
    fi
    rm -f "$apa_block" 2>/dev/null || true
    if write_profile_file "$apa_target" "$apa_newfile" "$(manual_load_line)"; then
      if [ "$apa_state" = 'complete' ]; then
        say "Updated the trama completion block in $apa_target"
      else
        say "Enabled tab completion in $apa_target"
      fi
    fi
  else
    {
      if [ "$apa_start" -gt 1 ]; then
        head -n "$((apa_start - 1))" "$apa_target"
      fi
      tail -n "+$((apa_end + 1))" "$apa_target"
    } > "$apa_newfile"
    apa_remaining_size="$(wc -c < "$apa_newfile" | tr -d ' ')"
    if [ "$shell_name" = 'fish' ] && [ "$apa_remaining_size" -eq 0 ] && [ ! -L "$apa_target" ]; then
      rm -f "$apa_newfile" 2>/dev/null || true
      if rm -f "$apa_target" 2>/dev/null; then
        say "Removed the trama completion file $apa_target"
      else
        warn "could not remove $apa_target"
      fi
    else
      if write_profile_file "$apa_target" "$apa_newfile" "$(manual_load_line)"; then
        say "Removed the trama completion block from $apa_target"
      fi
    fi
    case "$apa_manual_output" in
      *'MANUAL '*)
        apa_manual_line="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { sub(/^MANUAL [0-9]+ /, ""); print; exit }')"
        apa_manual_number="$(printf '%s\n' "$apa_manual_output" | awk '/^MANUAL / { print $2; exit }')"
        warn "$apa_manual_target has a manual tab completion line that Trama did not add; remove it yourself: line $apa_manual_number: $apa_manual_line"
        ;;
    esac
    case "$apa_manual_output" in
      *'PASTED '*)
        apa_pasted_line="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { sub(/^PASTED [0-9]+ /, ""); print; exit }')"
        apa_pasted_number="$(printf '%s\n' "$apa_manual_output" | awk '/^PASTED / { print $2; exit }')"
        warn "$apa_target has a pasted completion script that Trama did not add; remove it yourself: line $apa_pasted_number: $apa_pasted_line"
        ;;
    esac
  fi
}

show_manual_enable() {
  show_path="$profile_file"
  say "Tab completion was not changed for $shell_name (no terminal or CI)."
  say "To load it in the current session, run: $(manual_load_line)"
  say "To enable it with the installer, run it again with TRAMA_COMPLETION=yes, or add that line to $show_path."
}

uninstall_trama() {
  target="$install_dir/$binary"
  if [ -e "$target" ]; then
    rm -f "$target"
    say "Removed $target"
  else
    say "Nothing to remove at $target"
  fi
  detect_shell
  if [ "$shell_supported" = 'yes' ]; then
    resolve_profile_path
    if [ -n "$profile_file" ]; then
      if [ -e "$profile_file" ] || [ -L "$profile_file" ]; then
        if [ "$shell_name" = 'fish' ]; then
          fish_state="$(profile_block_state "$profile_file")"
          if [ "$fish_state" = 'complete' ]; then
            apply_profile_action 'remove'
          fi
        else
          apply_profile_action 'remove'
        fi
      fi
    fi
    report_kept_path_block
  fi
}

if [ "${1:-}" = "--uninstall" ]; then
  uninstall_trama
  exit 0
fi

resolve_release_pins
if [ -n "$resolve_announcement" ]; then
  say "$resolve_announcement"
fi

os="$(uname -s)"
[ "$os" = "Linux" ] || fail "unsupported operating system: $os (Linux only)"

machine="$(uname -m)"
case "$machine" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *) fail "unsupported architecture: $machine" ;;
esac

if [ -n "$download_base" ]; then
  case "$download_base" in
    https://*) ;;
    *)
      [ -d "$download_base" ] || fail "TRAMA_DOWNLOAD_BASE must be an https URL or a local folder"
      download_base="$(cd "$download_base" && pwd)"
      ;;
  esac
fi

if [ -n "${TRAMA_COMPLETION:-}" ]; then
  completion_lower="$(trim_lower "$TRAMA_COMPLETION")"
  case "$completion_lower" in
    yes|no|ask) completion_mode="$completion_lower" ;;
    *) fail "invalid TRAMA_COMPLETION value '$TRAMA_COMPLETION' (expected yes, no or ask)" ;;
  esac
fi

detect_shell
resolve_profile_path

completion_action='skip'
if [ "$version_support" != 'skip' ]; then
  if [ "$shell_supported" != 'yes' ]; then
    if [ "$completion_mode" != 'no' ]; then
      warn "tab completion is not supported for shell '$shell_name'; Trama was installed without it. Supported shells: bash, zsh and fish."
    fi
  elif [ "$completion_mode" = 'no' ]; then
    completion_action='remove'
  elif [ "$completion_mode" = 'yes' ]; then
    completion_action='enable'
  else
    if can_prompt; then
      block_state="$(profile_block_state "$profile_file")"
      if [ "$block_state" = 'complete' ]; then
        prompt_default='yes'
        prompt_hint='[Y/n]'
      else
        prompt_default='no'
        prompt_hint='[y/N]'
      fi
      answer_decision=''
      prompt_text="Enable tab completion for $shell_name? It adds a marked block to $profile_file. $prompt_hint"
      while :; do
        answer_value="$(read_prompt_answer "$prompt_text")"
        answer_clean="$(trim_lower "$answer_value")"
        case "$answer_clean" in
          '')
            answer_decision="$prompt_default"
            break
            ;;
          y|yes|s|si)
            answer_decision='yes'
            break
            ;;
          n|no)
            answer_decision='no'
            break
            ;;
          *)
            printf 'Please answer y or n.\n' >&2
            ;;
        esac
      done
      if [ "$answer_decision" = 'yes' ]; then
        completion_action='enable'
      else
        completion_action='remove'
      fi
    else
      completion_action='info'
    fi
  fi
fi

if [ "$version_support" = 'warn' ] && [ "$completion_action" != 'skip' ]; then
  warn "Trama 1.5.0 and 1.5.1 have known Tab completion bugs; update to 1.5.2 or newer."
fi

if [ "$completion_action" = 'enable' ]; then
  if [ -n "${SUDO_USER:-}" ] && [ "$(id -u)" -eq 0 ]; then
    block_completion_request "the installer was run with sudo (SUDO_USER=$SUDO_USER, uid 0); it would configure the wrong user's profile. Repeat the installer without sudo as $SUDO_USER." "" ""
  fi
  check_target_managed "$profile_file"
  check_target_permissions "$profile_file"
  check_noexec_install_dir
fi

if [ "$resolve_version" = 'latest' ]; then
  if [ -n "$download_base" ]; then
    base="$download_base"
  else
    base="https://github.com/$repo/releases/latest/download"
  fi
else
  if [ -n "$download_base" ]; then
    base="$download_base"
  else
    base="https://github.com/$repo/releases/download/v$resolve_version"
  fi
fi

name="trama-linux-$arch"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

fetch() {
  url="$1"
  out="$2"
  case "$url" in
    /*|.*)
      if cp "$url" "$out"; then
        return 0
      fi
      return 1
      ;;
    https://*)
      if command -v curl >/dev/null 2>&1; then
        if curl -fsSL "$url" -o "$out"; then
          return 0
        fi
        return 1
      elif command -v wget >/dev/null 2>&1; then
        if wget -nv "$url" -O "$out"; then
          return 0
        fi
        return 1
      else
        fail "curl or wget is required"
      fi
      ;;
    *)
      fail "downloads must use https or a local folder"
      ;;
  esac
}

say "Downloading $name"
if ! fetch "$base/$name" "$tmp/$name"; then
  fail "could not download Trama $resolve_version from $base/$name: nothing was installed or changed."
fi
if ! fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS"; then
  fail "could not download Trama $resolve_version from $base/SHA256SUMS: nothing was installed or changed."
fi

expected="$(tr -d '\r' < "$tmp/SHA256SUMS" | awk -v name="$name" '$2 == name { print $1 }')"
[ -n "$expected" ] || fail "SHA256SUMS has no entry for $name"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$name" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "$tmp/$name" | awk '{ print $1 }')"
else
  fail "sha256sum or shasum is required to verify the download"
fi

if [ "$actual" != "$expected" ]; then
  rm -f "$tmp/$name"
  fail "checksum mismatch for $name (expected $expected, got $actual)"
fi

mkdir -p "$install_dir"
cp "$tmp/$name" "$install_dir/$binary"
chmod 755 "$install_dir/$binary"
say "Installed $install_dir/$binary"

if [ "$completion_action" = 'enable' ] || [ "$completion_action" = 'remove' ]; then
  apply_profile_action "$completion_action"
elif [ "$completion_action" = 'info' ]; then
  show_manual_enable
fi

if [ "$completion_action" = 'enable' ] && [ "$shell_name" = 'bash' ]; then
  install_bash_login_warning
fi

found="$(command -v trama 2>/dev/null || true)"
if [ -n "$found" ] && [ "$found" != "$install_dir/$binary" ]; then
  say "Warning: another trama is earlier in PATH: $found. Remove it or reorder PATH so $install_dir/$binary wins."
fi

if ! command -v git >/dev/null 2>&1; then
  say "Warning: git was not found; Trama needs git 2.30 or newer."
else
  git_version="$(git --version 2>/dev/null | awk '{ print $3 }')"
  git_major="$(printf '%s' "$git_version" | cut -d. -f1)"
  git_minor="$(printf '%s' "$git_version" | cut -d. -f2)"
  if [ -n "$git_major" ] && [ -n "$git_minor" ]; then
    if [ "$git_major" -lt 2 ] || { [ "$git_major" -eq 2 ] && [ "$git_minor" -lt 30 ]; }; then
      say "Warning: git $git_version is older than 2.30."
    fi
  fi
fi

case ":$PATH:" in
  *":$install_dir:"*) ;;
  *)
    say ""
    if [ -n "${TRAMA_INSTALL_DIR:-}" ]; then
      show_custom_path_command
    else
      apply_default_path_block
    fi
    if [ "$completion_action" = 'enable' ]; then
      say "Tab completion will work once trama is in your PATH."
    fi
    ;;
esac
