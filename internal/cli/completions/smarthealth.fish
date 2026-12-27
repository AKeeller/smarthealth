function __smarthealth_options
    set -l words (commandline -opc)
    # Keep file completion active for the argument of a single-use option.
    if set -q argv[1]; and test "$words[-1]" != "--$argv[1]"; and __fish_seen_argument -l $argv[1]
        return 1
    end
    for word in $words[2..]
        switch $word
            case completion -- '/dev/*' -h --help -v --version
                return 1
        end
    end
    return 0
end

function __smarthealth_stdin
    if not string match -qr -- '^(-|--(from-file|since)=-)$' (commandline -opc)
        echo -
    end
end

complete -c smarthealth -f
complete -c smarthealth -n 'test (count (commandline -opc)) -eq 1' -a completion -d 'Print a completion script'
complete -c smarthealth -n 'test (count (commandline -opc)) -eq 2; and __fish_seen_subcommand_from completion' -a 'bash zsh fish'
complete -c smarthealth -n 'not __fish_seen_subcommand_from completion -h --help -v --version; and not __fish_seen_argument -l from-file; and string match -q "/dev/*" -- (commandline -ct)' -F
complete -c smarthealth -n 'not __fish_seen_subcommand_from completion -h --help -v --version; and not __fish_seen_argument -l from-file' -a /dev/
complete -c smarthealth -n '__smarthealth_options from-file; and not __fish_seen_argument -s d -l device-type' -l from-file -r -F -a '(__smarthealth_stdin)' -d 'Analyze saved JSON offline'
complete -c smarthealth -n '__smarthealth_options since; and not __fish_seen_argument -s s -l summary -s w -l warnings-only' -l since -r -F -a '(__smarthealth_stdin)' -d 'Show daily SSD writes since an earlier capture'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -l from-file' -s d -l device-type -x -a 'auto ata sat scsi nvme sntasmedia sntjmicron sntrealtek' -d 'Override device type'
complete -c smarthealth -n __smarthealth_options -l timeout -x -a '5s 10s 30s 1m 2m' -d 'Set per-command timeout'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -s a -s w -l all -l warnings-only -l json -l since' -s s -l summary -d 'Show compact overview'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -s s -l summary -l since' -s w -l warnings-only -d 'Show problematic attributes'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -s s -l summary' -s a -l all -d 'Include supplementary attributes'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -s s -l summary -l json -l markdown' -l json -d 'Output JSON'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -l json -l markdown' -l markdown -d 'Output a Markdown report or summary table'
complete -c smarthealth -n __smarthealth_options -l redact -d 'Hide device paths and model names'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -l celsius -l fahrenheit' -l celsius -d 'Use Celsius for text reports'
complete -c smarthealth -n '__smarthealth_options; and not __fish_seen_argument -l celsius -l fahrenheit' -l fahrenheit -d 'Use Fahrenheit for text reports'
complete -c smarthealth -n __smarthealth_options -l no-color -d 'Disable terminal colors'
complete -c smarthealth -n __smarthealth_options -s h -l help -d 'Show help'
complete -c smarthealth -n __smarthealth_options -s v -l version -d 'Show version'
