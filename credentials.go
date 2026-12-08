// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
	"jpostsearch/internal/keystore"
)

var adzunaStore = keystore.SystemStore()

func runAdzunaCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New("usage: jpost-standalone adzuna setup|import|remove (no credential arguments)")
	}
	var err error
	switch args[0] {
	case "setup":
		return setupAdzunaTerminal(ctx, in, out)
	case "import":
		err = adzunaStore.ImportAdzuna(keystore.DefaultDataDir())
	case "remove":
		err = adzunaStore.RemoveAdzuna()
	default:
		return errors.New("use adzuna setup, adzuna import, or adzuna remove")
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Adzuna credential store updated.")
	return err
}

func setupAdzuna(ctx context.Context, prompt func(string) (string, error), out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id, err := prompt("Adzuna app ID: ")
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	key, err := prompt("Adzuna API key (hidden): ")
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := adzunaStore.SaveAdzuna(id, key); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Adzuna credentials saved in the OS credential store.")
	return err
}

func setupAdzunaTerminal(ctx context.Context, in io.Reader, out io.Writer) (err error) {
	file, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return errors.New("run adzuna setup in an interactive terminal (use ssh -t for remote setup)")
	}
	fd := int(file.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return errors.New("could not prepare hidden terminal input")
	}
	defer func() {
		if term.Restore(fd, state) != nil {
			err = errors.Join(err, errors.New("could not restore terminal settings"))
		}
	}()
	terminal := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{file, out}, "")
	return setupAdzuna(ctx, func(label string) (string, error) {
		return readHidden(ctx, terminal, label)
	}, terminal)
}

func readHidden(ctx context.Context, terminal *term.Terminal, label string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	type answer struct {
		value string
		err   error
	}
	done := make(chan answer, 1)
	// A canceled setup returns to main, which exits and releases the native read.
	go func() { value, err := terminal.ReadPassword(label); done <- answer{value, err} }()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-done:
		if result.err != nil {
			return "", errors.New("credential entry canceled; nothing was saved")
		}
		return result.value, ctx.Err()
	}
}
