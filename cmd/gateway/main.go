// cirrusux-gateway serves the panel: on the server itself (single setup)
// or on an always-on machine beside a server that sleeps (split setup).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/gateway"
	"cirrusux/internal/githost"
	"cirrusux/internal/seal"
	"cirrusux/internal/version"
	"cirrusux/web"
)

func main() {
	// git runs this program as the hook that checks a push (githost/prereceive.go).
	if hook, ok := githost.IsHookCall(os.Args); ok {
		os.Exit(githost.RunHook(hook))
	}
	showVersion := flag.Bool("version", false, "print the version and exit")
	envFile := flag.String("env", "", "read settings from this NAME=value file, as systemd's EnvironmentFile= would (for runit and other init systems)")
	setPassword := flag.Bool("set-password", false, "read a new password for the local address (CIRRUS_LOCAL_LISTEN) from standard input, one line, and store its hash in CIRRUS_DATA_DIR; run as the gateway's user")
	flag.Parse()
	if *showVersion {
		fmt.Println("cirrusux-gateway", version.String())
		return
	}
	if *envFile != "" {
		if err := gateway.LoadEnvFile(*envFile); err != nil {
			slog.Error("config", "err", err)
			os.Exit(2)
		}
	}
	if *setPassword {
		if err := setLocalPassword(); err != nil {
			fmt.Fprintln(os.Stderr, "cirrusux-gateway:", err)
			os.Exit(1)
		}
		return
	}
	box, err := seal.FromService(seal.Gateway)
	if err == nil {
		err = box.OpenEnviron()
	}
	if err != nil {
		slog.Error("stored secrets", "err", err)
		os.Exit(2)
	}
	cfg, err := gateway.ConfigFromEnv()
	if err == nil && cfg.Dev && !box.Ready() {
		box, err = gateway.DevBox(cfg.DataDir)
	}
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(2)
	}
	cfg.Box = box
	// The panel's socket first, before anything else runs (its mode is set
	// through the process's umask).
	var sock net.Listener
	if cfg.Socket != "" {
		if sock, err = gateway.ListenSocket(cfg.Socket, cfg.SocketGroup); err != nil {
			slog.Error("socket", "err", err)
			os.Exit(1)
		}
	}
	store, err := gateway.OpenStore(cfg.DataDir)
	if err != nil {
		slog.Error("store", "err", err)
		os.Exit(1)
	}
	ownLog := gateway.OpenOwnLog(cfg.DataDir)
	log.SetOutput(io.MultiWriter(os.Stderr, ownLog)) // slog writes through it
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	popt := gateway.PowerFromConfig(cfg)
	popt.ReportedMAC = func() string {
		if s := store.Snapshot(); s != nil {
			return s.WakeMAC
		}
		return ""
	}
	power := gateway.NewPower(popt)
	go power.Run(ctx)

	gw := gateway.NewServer(cfg, store, power, web.Dist())
	gw.OwnLog = ownLog
	gw.NoteArrivals()
	go gw.RunDigest(ctx)
	go gw.RunAlerts(ctx)
	go gw.RunReleaseCheck(ctx)
	go gw.RunTimers(ctx)
	go gw.RunQueue(ctx)
	go gw.RunGitCare(ctx)
	gw.ResumeSetup()

	newServer := func(h http.Handler) *http.Server {
		return &http.Server{
			Addr:              cfg.Listen,
			Handler:           h,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       60 * time.Second,
			// Requests end with the process, so the agent's long poll doesn't
			// hold up a shutdown.
			BaseContext: func(net.Listener) context.Context { return ctx },
		}
	}
	srv, panel := newServer(gw.Handler()), (*http.Server)(nil)
	if sock != nil {
		// The panel is on the socket; the TCP address keeps the agent's routes.
		srv, panel = newServer(gw.AgentHandler()), newServer(gw.SocketHandler())
		go func() {
			if err := panel.Serve(sock); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("serve socket", "err", err)
				os.Exit(1)
			}
		}()
	}
	var local *http.Server
	if cfg.Local.On() {
		tlsCfg, fp, err := gateway.LocalTLS(cfg)
		if err != nil {
			slog.Error("local address", "err", err)
			os.Exit(1)
		}
		local = newServer(gw.LocalHandler())
		local.Addr, local.TLSConfig = cfg.Local.Listen, tlsCfg
		go func() {
			if err := local.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("serve local address", "err", err)
				os.Exit(1)
			}
		}()
		slog.Info("panel on the local network", "addr", cfg.Local.Listen, "certificate-sha256", fp)
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		gw.Close() // stops Git actions still running; each logs how it ended
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
		if panel != nil {
			_ = panel.Shutdown(sctx) // also removes the socket file
		}
		if local != nil {
			_ = local.Shutdown(sctx)
		}
	}()
	slog.Info("gateway listening", "version", version.String(), "addr", cfg.Listen, "socket", cfg.Socket, "dev", cfg.Dev, "setup", cfg.Setup, "server", cfg.ServerName, "modelInEnv", cfg.AssistantEnabled())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
	// ListenAndServe returns as soon as Shutdown starts; let requests in
	// flight (a snapshot or audit write) finish first.
	<-stopped
}

// setLocalPassword stores the password on standard input (one line, as
// `cirrusux-setup panel-passwd` sends it) for the local address.
func setLocalPassword() error {
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 2048))
	if err != nil {
		return err
	}
	pw, _, _ := strings.Cut(string(b), "\n")
	pw = strings.TrimSuffix(pw, "\r")
	dir := os.Getenv("CIRRUS_DATA_DIR")
	if dir == "" {
		dir = "/var/lib/cirrusux-gateway"
	}
	if err := gateway.SetLocalPassword(dir, pw); err != nil {
		return err
	}
	fmt.Println("Password set. Anyone signed in on the local address is signed out.")
	return nil
}
