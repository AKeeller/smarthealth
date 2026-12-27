package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"smarthealth/internal/smartctl"
)

// An explicitly empty path must never fall back to live discovery.
func captureFlag(path *string) func(string) error {
	return func(value string) error {
		if value == "" || *path != "" {
			return errors.New("supply one capture file or - for stdin")
		}
		*path = value
		return nil
	}
}

func (a App) readCaptures(ctx context.Context, fromFile, since string, redact bool) (current, previous smartctl.Result, err error) {
	inputs := [...]struct {
		flag, path string
		dst        *smartctl.Result
	}{
		{"--from-file", fromFile, &current},
		{"--since", since, &previous},
	}
	// Report a bad filename before consuming or waiting for stdin.
	if fromFile == "-" {
		inputs[0], inputs[1] = inputs[1], inputs[0]
	}
	for _, file := range inputs {
		if file.path == "" {
			continue
		}
		*file.dst, err = a.readCapture(ctx, file.path)
		if err != nil {
			var pathErr *os.PathError
			if redact && errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return current, previous, fmt.Errorf("%s: %w", file.flag, err)
		}
	}
	return current, previous, nil
}

func (a App) readCapture(ctx context.Context, path string) (smartctl.Result, error) {
	if err := ctx.Err(); err != nil {
		return smartctl.Result{}, err
	}
	if path == "-" {
		if a.In == nil {
			return smartctl.Result{}, errors.New("standard input unavailable")
		}
		// An inherited stdin may block indefinitely without supporting read
		// deadlines. Let the command exit on interruption even if the writer
		// keeps its pipe open.
		type capture struct {
			result smartctl.Result
			err    error
		}
		done := make(chan capture, 1)
		go func() {
			r, err := smartctl.ParseCapture(a.In)
			done <- capture{r, err}
		}()
		select {
		case <-ctx.Done():
			return smartctl.Result{}, ctx.Err()
		case c := <-done:
			return c.result, c.err
		}
	}
	// Refuse device nodes and named pipes before opening them. Streams can
	// be passed explicitly on stdin.
	info, err := os.Stat(path)
	if err != nil {
		return smartctl.Result{}, err
	}
	if !info.Mode().IsRegular() {
		return smartctl.Result{}, errors.New("expected a regular file or - for stdin")
	}
	f, err := os.Open(path)
	if err != nil {
		return smartctl.Result{}, err
	}
	defer f.Close()
	return smartctl.ParseCapture(f)
}
