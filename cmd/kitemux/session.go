package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/mikeyangyun/kitemux/internal/remote"
)

const sessionUsage = `Usage: kitemux session probe [--dir /path] HOST`

func session(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(sessionUsage)
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Println(sessionUsage)
		return nil
	}
	if args[0] != "probe" {
		return errors.New(sessionUsage)
	}
	flags := flag.NewFlagSet("kitemux session probe", flag.ContinueOnError)
	dir := flags.String("dir", "", "absolute directory on the execution host (defaults to home)")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New(sessionUsage)
	}
	return remote.Probe(ctx, flags.Arg(0), *dir)
}
