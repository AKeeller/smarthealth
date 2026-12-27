#!/usr/bin/env bash
# Verify installed scripts match the CLI and work without disk access.
set -euo pipefail
bash_file=/usr/share/bash-completion/completions/smarthealth
zsh_file=/usr/share/zsh/vendor-completions/_smarthealth
fish_file=/usr/share/fish/vendor_completions.d/smarthealth.fish
smarthealth completion bash | cmp - "$bash_file"
smarthealth completion zsh | cmp - "$zsh_file"
smarthealth completion fish | cmp - "$fish_file"

source "$bash_file"
COMP_WORDS=(smarthealth --device-type = sntr)
COMP_CWORD=3
_smarthealth
[[ ${COMPREPLY[*]} == sntrealtek ]]
COMP_WORDS=(smarthealth /dev/null /dev/nu)
COMP_CWORD=2
_smarthealth
[[ ${COMPREPLY[*]} == /dev/null ]]
COMP_WORDS=(smarthealth --summary --js)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --summary --ce)
_smarthealth
[[ ${COMPREPLY[*]} == --celsius ]]
COMP_WORDS=(smarthealth --summary --mar)
_smarthealth
[[ ${COMPREPLY[*]} == --markdown ]]
COMP_WORDS=(smarthealth --json --mar)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --markdown --js)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --markdown --red)
_smarthealth
[[ ${COMPREPLY[*]} == --redact ]]
COMP_WORDS=(smarthealth --fahrenheit --ce)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --celsius --fa)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --from-file "$bash_file")
_smarthealth
[[ ${COMPREPLY[0]} == "$bash_file" ]]
COMP_WORDS=(smarthealth --from-file - --si)
COMP_CWORD=3
_smarthealth
[[ ${COMPREPLY[*]} == --since ]]
COMP_WORDS=(smarthealth --since earlier.json --su)
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]
COMP_WORDS=(smarthealth --from-file - --since -)
COMP_CWORD=4
_smarthealth
[[ ${#COMPREPLY[@]} == 0 ]]

zsh -n "$zsh_file"
zsh -f -c 'autoload -Uz compinit; compinit -D -u; [[ ${_comps[smarthealth]} == _smarthealth ]]'
fish -n "$fish_file"
fish -c 'complete -C "smarthealth -d sntr" | string match -q "sntrealtek*"'
fish -c 'complete -C "smarthealth completion z" | string match -q "zsh*"'
fish -c 'complete -C "smarthealth --summary --ce" | string match -q -- "--celsius*"'
fish -c 'complete -C "smarthealth --summary --mar" | string match -q -- "--markdown*"'
fish -c 'not complete -C "smarthealth --json --mar" | string match -q -- "--markdown*"'
fish -c 'not complete -C "smarthealth --markdown --js" | string match -q -- "--json*"'
fish -c 'complete -C "smarthealth --json --red" | string match -q -- "--redact*"'
fish -c 'not complete -C "smarthealth --fahrenheit --ce" | string match -q -- "--celsius*"'
fish -c 'not complete -C "smarthealth --celsius --fa" | string match -q -- "--fahrenheit*"'
fish -c 'complete -C "smarthealth --from-file - --si" | string match -q -- "--since*"'
fish -c 'not complete -C "smarthealth --since earlier.json --si" | string match -q -- "--since*"'
fish -c 'complete -C "smarthealth --since $argv[1]" | string match -q -- "$argv[1]*"' "$fish_file"
fish -c 'not complete -C "smarthealth --from-file=- --since " | string match -q -- "-*"'
