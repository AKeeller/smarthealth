_smarthealth() {
    local cur=${COMP_WORDS[COMP_CWORD]} prev=${COMP_WORDS[COMP_CWORD-1]}
    local types='auto ata sat scsi nvme sntasmedia sntjmicron sntrealtek'
    local times='5s 10s 30s 1m 2m' choices='' prefix='' item word i
    local summary=0 filters=0 paths=0
    COMPREPLY=()
    if [[ ${COMP_WORDS[1]} == completion && $COMP_CWORD -gt 1 ]]; then
        (( COMP_CWORD == 2 )) || return 0
        choices='bash zsh fish'
    else
        for ((i=1; i<COMP_CWORD; i++)); do
            word=${COMP_WORDS[i]}
            case $word in
                --|/dev/*) paths=1; break ;;
                -s|--summary) summary=1 ;;
                -w|--warnings-only|-a|--all|--json) filters=1 ;;
                -h|--help|-v|--version) return 0 ;;
            esac
        done
        if (( ! paths )); then
            # Bash normally splits '=' into a separate completion word.
            if [[ $cur == = ]]; then
                cur=''
            elif [[ $prev == = && $COMP_CWORD -ge 2 ]]; then
                prev=${COMP_WORDS[COMP_CWORD-2]}
            elif [[ $cur == *=* ]]; then
                prev=${cur%%=*}
                prefix=$prev=
                cur=${cur#*=}
            fi
            case $prev in
                -d|--device-type) choices=$types ;;
                --timeout) choices=$times ;;
                *)
                    choices='-d --device-type --timeout --fahrenheit --no-color -h --help -v --version'
                    if (( ! filters )); then choices+=' -s --summary'; fi
                    if (( ! summary )); then choices+=' -a --all -w --warnings-only --json'; fi
                    if (( COMP_CWORD == 1 )); then choices+=' completion'; fi
                    choices+=' /dev/'
                    ;;
            esac
        fi
        if [[ $cur == /dev/* || $cur == /dev || $cur == / || $cur == /d || $cur == /de ]]; then
            compopt -o filenames 2>/dev/null || true
            while IFS= read -r item; do COMPREPLY+=("$item"); done < <(compgen -f -- "$cur")
            return 0
        fi
        if (( paths )); then choices=/dev/; fi
    fi
    for item in $choices; do
        if [[ $item == "$cur"* ]]; then COMPREPLY+=("$prefix$item"); fi
    done
    if [[ ${COMPREPLY[0]-} == /dev/ ]]; then compopt -o nospace 2>/dev/null || true; fi
    return 0
}
complete -F _smarthealth smarthealth
