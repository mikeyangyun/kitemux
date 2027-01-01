package main

import (
	"context"
	"crypto/tls"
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
	"github.com/mikeyangyun/kitemux/web"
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
	const usage = "Usage: kitemux serve [--port 8787] [--manage [--lan [--lan-ip IP] [--lan-cert FILE --lan-key FILE]] | --session NAME ...]\n" + sessionUsage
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
	port := flags.Int("port", 8787, "console port on loopback and any enabled LAN address")
	lan := flags.Bool("lan", false, "allow QR pairing on trusted private Wi-Fi (HTTP unless a certificate is supplied)")
	lanIP := flags.String("lan-ip", "", "select a specific local private IPv4 address")
	cert := flags.String("lan-cert", "", "PEM certificate for the selected LAN IP")
	key := flags.String("lan-key", "", "PEM key for the LAN certificate")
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
	if !*lan && (*lanIP != "" || *cert != "" || *key != "") {
		return errors.New("LAN options require --lan")
	}
	if *lan && (!*manage || len(allowed) != 0) {
		return errors.New("--lan requires --manage without --session")
	}
	if (*cert == "") != (*key == "") {
		return errors.New("supply both --lan-cert and --lan-key")
	}
	if *lan && web.Development {
		return errors.New("phone access requires the bundled web UI, use make wifi")
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	localHost := webHost("127.0.0.1", *port, false)
	console := server.NewConsole(localHost, allowed)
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
		console = server.NewManagement(localHost, ws)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("start KiteMux: %w", err)
	}
	defer listener.Close()
	var endpoints []endpoint
	if *lan {
		prefix, err := discoverLAN(*lanIP)
		if err != nil {
			return err
		}
		host := net.JoinHostPort(prefix.Addr().String(), strconv.Itoa(*port))
		originHost := webHost(prefix.Addr().String(), *port, *cert != "")
		phone := httpServer(console.EnableLAN(originHost, prefix, *cert != ""))
		if *cert != "" {
			pair, err := tls.LoadX509KeyPair(*cert, *key)
			if err != nil {
				return fmt.Errorf("load LAN certificate: %w", err)
			}
			phone.TLSConfig = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
		} else {
			slog.Warn("LAN HTTP is unencrypted. Use only on trusted private Wi-Fi")
		}
		mobile, err := net.Listen("tcp4", host)
		if err != nil {
			return fmt.Errorf("start phone access: %w", err)
		}
		defer mobile.Close()
		endpoints = append(endpoints, endpoint{mobile, phone})
		slog.Info("Unlock the local console and select Pair phone", "LAN", host)
	}
	endpoints = append(endpoints, endpoint{listener, httpServer(console.Handler())})
	slog.Info("KiteMux listening", "url", "http://"+localHost)
	if *manage || len(allowed) > 0 {
		fmt.Println("Terminal access code:", console.Code())
	}
	return serve(ctx, endpoints)
}

type endpoint struct {
	listener net.Listener
	server   *http.Server
}

func serve(ctx context.Context, endpoints []endpoint) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, len(endpoints))
	for _, ep := range endpoints {
		ep.server.BaseContext = func(net.Listener) context.Context { return ctx }
		go func() {
			if ep.server.TLSConfig != nil {
				done <- ep.server.ServeTLS(ep.listener, "", "")
			} else {
				done <- ep.server.Serve(ep.listener)
			}
		}()
	}

	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
	}
	cancel()
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	for _, ep := range endpoints {
		err = errors.Join(err, ep.server.Shutdown(shutdown))
	}
	return err
}

// Browser Host and Origin values omit default web ports.
func webHost(ip string, port int, secure bool) string {
	if (!secure && port == 80) || (secure && port == 443) {
		return ip
	}
	return net.JoinHostPort(ip, strconv.Itoa(port))
}

func httpServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
