package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/mikeyangyun/kitemux/internal/server"
	"github.com/mikeyangyun/kitemux/internal/session"
	"github.com/mikeyangyun/kitemux/internal/workspace"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	const usage = "Usage: kitemux serve [--port 8787] [--manage | --session NAME ...]\n" + sessionUsage
	if len(args) > 0 && args[0] == "session" {
		return runSession(ctx, args[1:])
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) == 0 || args[0] != "serve" {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("kitemux serve", flag.ContinueOnError)
	port := flags.Int("port", 8787, "HTTP port on 127.0.0.1")
	manage := flags.Bool("manage", false, "allow the unlocked browser to manage hosts, shells and Codex sessions")
	allowed := make(map[string]session.Record)
	flags.Func("session", "allow an existing run in the browser (repeatable)", func(name string) error {
		store, err := sessionStore()
		if err != nil {
			return err
		}
		record, err := store.Load(name)
		if err != nil {
			return err
		}
		allowed[name] = record
		return nil
	})
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New(usage)
	}
	if *port < 1 || *port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}

	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	console := server.NewConsole(address, allowed)
	if *manage {
		if len(allowed) > 0 {
			return errors.New("choose either --manage or --session")
		}
		store, err := sessionStore()
		if err != nil {
			return err
		}
		ws, err := workspace.Open(store)
		if err != nil {
			return fmt.Errorf("load managed hosts and sessions: %w", err)
		}
		defer ws.Close()
		console = server.NewManagement(address, ws)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("start KiteMux: %w", err)
	}
	srv := &http.Server{
		Handler:           console.Handler(),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	slog.Info("KiteMux listening", "url", "http://"+listener.Addr().String())
	if *manage || len(allowed) > 0 {
		fmt.Println("Terminal access code:", console.Code())
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
