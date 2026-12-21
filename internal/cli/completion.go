package cli

import (
	"embed"
	"fmt"
)

//go:embed completions/*
var completions embed.FS

func (a App) completion(args []string) int {
	const synopsis = "Usage: smarthealth completion {bash|zsh|fish}"
	if len(args) != 1 {
		fmt.Fprintln(a.Err, synopsis)
		return 4
	}
	var file string
	switch args[0] {
	case "-h", "--help":
		fmt.Fprintln(a.Terminal.Out, synopsis)
		return 0
	case "bash":
		file = "smarthealth.bash"
	case "zsh":
		file = "_smarthealth"
	case "fish":
		file = "smarthealth.fish"
	default:
		fmt.Fprintf(a.Err, "Unsupported shell %q. %s\n", args[0], synopsis)
		return 4
	}
	script, err := completions.ReadFile("completions/" + file)
	if err == nil {
		_, err = a.Terminal.Out.Write(script)
	}
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 4
	}
	return 0
}
