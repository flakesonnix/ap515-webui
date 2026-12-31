# bash completion for ap515-webui (self-contained; no bash-completion library required)
#
# Install:
#   source contrib/ap515-webui.bash
# or install system-wide:
#   sudo cp contrib/ap515-webui.bash /etc/bash_completion.d/ap515-webui
# Then open a new shell (or source the installed file).

_ap515_webui() {
    local cur prev flag value_prefix value
    local -a flags=(-listen -ap-url -ap-user -state-dir -token -timeout -mock -once -version)

    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]:-}"
    prev=""
    if (( COMP_CWORD > 0 )); then
        prev="${COMP_WORDS[COMP_CWORD-1]:-}"
    fi

    # Suppress default filename completion; values are completed (or not) below.
    compopt +o default 2>/dev/null || true

    case "$prev" in
        -timeout)
            COMPREPLY=( $(compgen -W "20s 45s 1m" -- "$cur") )
            return 0
            ;;
        -listen|-ap-url|-ap-user|-state-dir|-token)
            return 0
            ;;
    esac

    # Handle -flag=value form.
    case "$cur" in
        -*=*)
            flag="${cur%%=*}"
            value_prefix="${cur#*=}"
            if [[ "$flag" == "-timeout" ]]; then
                for value in 20s 45s 1m; do
                    if [[ "$value" == "$value_prefix"* ]]; then
                        COMPREPLY+=("$flag=$value")
                    fi
                done
            fi
            return 0
            ;;
    esac

    COMPREPLY=( $(compgen -W "${flags[*]}" -- "$cur") )
    return 0
}

complete -F _ap515_webui ap515-webui
