_trama_complete() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local -a words=()
    # Rebuild the logical words from the line up to the cursor: bash splits
    # COMP_WORDS on COMP_WORDBREAKS (including ':') so ':pu' arrives as ':' 'pu'.
    local line="${COMP_LINE:0:COMP_POINT}"
    local length=${#line}
    local token=""
    local have=0
    local quote=""
    local i ch
    for ((i = 0; i < length; i++)); do
        ch="${line:i:1}"
        if [[ -n "$quote" ]]; then
            if [[ "$quote" == '"' && "$ch" == '\' && $((i + 1)) -lt $length ]]; then
                i=$((i + 1))
                token+="${line:i:1}"
            elif [[ "$ch" == "$quote" ]]; then
                quote=""
            else
                token+="$ch"
            fi
        else
            case "$ch" in
                ' '|$'\t')
                    if [[ $have -eq 1 ]]; then
                        words+=("$token")
                        token=""
                        have=0
                    fi
                    ;;
                '"'|"'")
                    quote="$ch"
                    have=1
                    ;;
                '\')
                    if [[ $((i + 1)) -lt $length ]]; then
                        i=$((i + 1))
                        token+="${line:i:1}"
                        have=1
                    fi
                    ;;
                *)
                    token+="$ch"
                    have=1
                    ;;
            esac
        fi
    done
    if [[ $have -eq 1 ]]; then
        words+=("$token")
    elif [[ $length -gt 0 ]]; then
        words+=("")
    fi
    if (( ${#words[@]} > 0 )); then
        words=("${words[@]:1}")
    fi
    local output directive
    output="$(trama __complete "${words[@]}" 2>/dev/null)" || return 0
    directive="${output##*$'\n'}"
    case "$directive" in
        :files)
            COMPREPLY=( $(compgen -f -- "$cur") )
            return 0
            ;;
        :dirs)
            COMPREPLY=( $(compgen -d -- "$cur") )
            return 0
            ;;
    esac
    local lines=()
    local text
    while IFS= read -r text; do
        lines+=("$text")
    done <<< "$output"
    local logical_current=""
    if (( ${#words[@]} > 0 )); then
        logical_current="${words[${#words[@]}-1]}"
    fi
    local shell_word="$cur"
    local prefix=""
    if [[ "$cur" == ":" ]]; then
        # With only ':' as the current COMP_WORD, readline replaces the text
        # after the colon, so offer the suffix and filter with an empty prefix.
        prefix=":"
        shell_word=""
    elif [[ -n "$cur" && "$logical_current" == *"$cur" ]]; then
        prefix="${logical_current%"$cur"}"
    fi
    local values=()
    local count=${#lines[@]}
    local value
    for ((i = 0; i < count - 1; i++)); do
        value="${lines[$i]%%$'\t'*}"
        if [[ -n "$prefix" && "$value" == "$prefix"* ]]; then
            value="${value#"$prefix"}"
        fi
        values+=("$value")
    done
    if (( ${#values[@]} == 0 )); then
        COMPREPLY=()
        return 0
    fi
    COMPREPLY=( $(compgen -W "${values[*]}" -- "$shell_word") )
}
complete -o nospace -F _trama_complete trama
