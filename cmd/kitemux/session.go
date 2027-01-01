package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mikeyangyun/kitemux/internal/remote"
	"github.com/mikeyangyun/kitemux/internal/session"
)

const sessionUsage = `Usage: kitemux session probe [--dir /path] [--codex] HOST
       kitemux session start [--dir /path] [--counter | --codex] HOST NAME
       kitemux session inspect NAME
       kitemux session attach NAME
       kitemux session stop NAME

Use a new name for each run. Detach with Ctrl-b then d. Reattach with the same name.`

func sessionStore() (session.Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return session.Store{}, err
	}
	return session.Store{Dir: filepath.Join(home, ".kitemux", "sessions")}, nil
}

func runSession(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(sessionUsage)
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Println(sessionUsage)
		return nil
	}
	store, err := sessionStore()
	if err != nil {
		return err
	}
	action := args[0]
	switch action {
	case "probe", "start":
		return launch(ctx, store, action, args[1:])
	case "inspect", "attach", "stop":
		if len(args) != 2 {
			return errors.New(sessionUsage)
		}
		record, err := store.Load(args[1])
		if err != nil {
			return err
		}
		switch action {
		case "inspect":
			return remote.Inspect(ctx, record)
		case "attach":
			return remote.Attach(ctx, record)
		case "stop":
			if err := remote.Stop(ctx, record); err != nil {
				return err
			}
			fmt.Printf("Stopped tmux session %s.\n", args[1])
			return nil
		}
	}
	return errors.New(sessionUsage)
}

func launch(ctx context.Context, store session.Store, action string, args []string) error {
	flags := flag.NewFlagSet("kitemux session "+action, flag.ContinueOnError)
	dir := flags.String("dir", "", "absolute directory on the execution host (defaults to home)")
	codex := flags.Bool("codex", false, "use interactive Codex CLI on the execution host")
	var counter bool
	if action == "start" {
		flags.BoolVar(&counter, "counter", false, "run a continuity counter instead of a shell")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	kind := session.Shell
	switch {
	case *codex && counter:
		return errors.New("choose either --codex or --counter")
	case *codex:
		kind = session.Codex
	case counter:
		kind = session.Counter
	}
	if action == "probe" {
		if flags.NArg() != 1 {
			return errors.New(sessionUsage)
		}
		return remote.Probe(ctx, flags.Arg(0), *dir, kind)
	}
	if flags.NArg() != 2 {
		return errors.New(sessionUsage)
	}
	host, name := flags.Arg(0), flags.Arg(1)
	if err := remote.ValidateTarget(host, *dir); err != nil {
		return err
	}
	if kind == session.Codex {
		if !session.ValidName(name) {
			return errors.New("invalid session name")
		}
		if err := remote.Probe(ctx, host, *dir, kind); err != nil {
			return fmt.Errorf("Codex preflight failed: %w", err)
		}
	}
	record, err := store.Reserve(name, host, kind)
	if err != nil {
		return err
	}
	if err := remote.Start(ctx, record, *dir); err != nil {
		return fmt.Errorf("start unconfirmed: %w. Check with kitemux session inspect %s", err, name)
	}
	fmt.Printf("Attach with kitemux session attach %s\n", name)
	return nil
}
