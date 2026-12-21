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

zsh -n "$zsh_file"
zsh -f -c 'autoload -Uz compinit; compinit -D -u; [[ ${_comps[smarthealth]} == _smarthealth ]]'
fish -n "$fish_file"
fish -c 'complete -C "smarthealth -d sntr" | string match -q "sntrealtek*"'
fish -c 'complete -C "smarthealth completion z" | string match -q "zsh*"'
