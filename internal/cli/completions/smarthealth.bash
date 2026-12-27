_smarthealth() {
    local cur=${COMP_WORDS[COMP_CWORD]} prev=${COMP_WORDS[COMP_CWORD-1]}
    local types='auto ata sat scsi nvme sntasmedia sntjmicron sntrealtek'
    local times='5s 10s 30s 1m 2m' choices='' prefix='' item word i
    local summary=0 filters=0 warnings=0 paths=0 offline=0 typed=0 since=0 stdin=0 unit=0 format=0
    COMPREPLY=()
    if [[ ${COMP_WORDS[1]} == completion && $COMP_CWORD -gt 1 ]]; then
        (( COMP_CWORD == 2 )) || return 0
        choices='bash zsh fish'
    else
        for ((i=1; i<COMP_CWORD; i++)); do
            word=${COMP_WORDS[i]}
            if [[ $word == - || $word == --from-file=- || $word == --since=- ]]; then stdin=1; fi
            case $word in
                --from-file|--from-file=*) offline=1 ;;
                --since|--since=*) since=1 ;;
                -d|--device-type|-d=*|--device-type=*) typed=1 ;;
                --|/dev/*) paths=1; break ;;
                -s|--summary) summary=1 ;;
                -w|--warnings-only) filters=1; warnings=1 ;;
                -a|--all) filters=1 ;;
                --json) filters=1; format=1 ;;
                --markdown) format=1 ;;
                --celsius|--fahrenheit) unit=1 ;;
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
                --from-file|--since)
                    compopt -o filenames 2>/dev/null || true
                    if (( ! stdin )) && [[ -z $cur || $cur == - ]]; then COMPREPLY+=("${prefix}-"); fi
                    while IFS= read -r item; do COMPREPLY+=("$prefix$item"); done < <(compgen -f -- "$cur")
                    return 0
                    ;;
                -d|--device-type) choices=$types ;;
                --timeout) choices=$times ;;
                *)
                    choices='--timeout --no-color --redact -h --help -v --version'
                    if (( ! unit )); then choices+=' --celsius --fahrenheit'; fi
                    if (( ! offline && ! typed )); then choices+=' --from-file'; fi
                    if (( ! offline )); then choices+=' -d --device-type /dev/'; fi
                    if (( ! since && ! summary && ! warnings )); then choices+=' --since'; fi
                    if (( ! filters && ! since )); then choices+=' -s --summary'; fi
                    if (( ! summary && ! since )); then choices+=' -w --warnings-only'; fi
                    if (( ! summary )); then choices+=' -a --all'; fi
                    if (( ! format )); then choices+=' --markdown'; fi
                    if (( ! format && ! summary )); then choices+=' --json'; fi
                    if (( COMP_CWORD == 1 )); then choices+=' completion'; fi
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
