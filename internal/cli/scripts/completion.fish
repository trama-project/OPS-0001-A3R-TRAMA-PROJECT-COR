function __trama_complete
    set -l tokens (commandline -opc)
    set -l current (commandline -ct)
    if test (count $tokens) -gt 0
        set -e tokens[1]
    end
    set -a tokens "$current"
    set -l output (trama __complete $tokens 2>/dev/null)
    if test (count $output) -lt 1
        return
    end
    set -l directive $output[-1]
    if test "$directive" = ":files"
        __fish_complete_path "$current"
        return
    end
    if test "$directive" = ":dirs"
        __fish_complete_directories "$current"
        return
    end
    if test "$directive" = ":none"
        return
    end
    if test (count $output) -gt 1
        for line in $output[1..-2]
            set -l parts (string split -m1 \t -- $line)
            if test (count $parts) -ge 2
                printf '%s\t%s\n' $parts[1] $parts[2]
            else
                printf '%s\n' $parts[1]
            end
        end
    end
end
complete -c trama -f -a '(__trama_complete)'
