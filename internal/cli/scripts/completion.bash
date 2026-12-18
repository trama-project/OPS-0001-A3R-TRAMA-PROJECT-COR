_trama_complete() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local words=("${COMP_WORDS[@]:1:COMP_CWORD}")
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
        :none)
            ;;
    esac
    local lines=()
    local line
    while IFS= read -r line; do
        lines+=("$line")
    done <<< "$output"
    local values=()
    local count=${#lines[@]}
    local i
    for ((i = 0; i < count - 1; i++)); do
        values+=("${lines[$i]%%$'\t'*}")
    done
    COMPREPLY=( $(compgen -W "${values[*]}" -- "$cur") )
}
complete -o nospace -F _trama_complete trama
