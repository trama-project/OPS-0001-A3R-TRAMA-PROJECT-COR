#compdef trama
_trama_complete() {
    local -a args raw entries
    args=("${(@)words[2,CURRENT]}")
    local output directive
    output="$(trama __complete "${(@)args}" 2>/dev/null)"
    [[ -z "$output" ]] && return 1
    directive="${output##*$'\n'}"
    case "$directive" in
        :files)
            _files
            return
            ;;
        :dirs)
            _files -/
            return
            ;;
        :none)
            ;;
    esac
    raw=("${(@f)output}")
    local i
    for ((i = 1; i < ${#raw[@]}; i++)); do
        local line="${raw[$i]}"
        local value="${line%%$'\t'*}"
        local desc="${line#*$'\t'}"
        value="${value//:/\\:}"
        entries+=("${value}:${desc}")
    done
    if (( ${#entries[@]} > 0 )); then
        _describe 'trama' entries
    fi
}
compdef _trama_complete trama
