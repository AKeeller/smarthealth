package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
	"smarthealth/internal/cli"
	"smarthealth/internal/render"
	"smarthealth/internal/smartctl"
)

var (
	version = "dev"
	commit  = "unknown"
	built   = "unknown"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	fd := int(os.Stdout.Fd())
	width, _, _ := term.GetSize(fd)
	_, disabled := os.LookupEnv("NO_COLOR")
	app := cli.App{
		Version: version, Commit: commit, Built: built,
		In: os.Stdin, Err: os.Stderr,
		Client: smartctl.Client{Run: smartctl.Execute},
		Terminal: render.Terminal{
			Out: os.Stdout, Width: width,
			Color: term.IsTerminal(fd) && !disabled && os.Getenv("TERM") != "dumb",
		},
	}
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
