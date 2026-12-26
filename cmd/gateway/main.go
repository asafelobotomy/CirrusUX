// cirrusux-gateway serves the panel: on the server itself (single setup)
// or on an always-on machine beside a server that sleeps (split setup).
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
	"syscall"
	"time"

	"cirrusux/internal/gateway"
	"cirrusux/internal/version"
	"cirrusux/web"
)

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	envFile := flag.String("env", "", "read settings from this NAME=value file, as systemd's EnvironmentFile= would (for runit and other init systems)")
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
	cfg, err := gateway.ConfigFromEnv()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(2)
	}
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
	go gw.RunDigest(ctx)
	go gw.RunReleaseCheck(ctx)
	go gw.RunTimers(ctx)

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
	}()
	slog.Info("gateway listening", "version", version.String(), "addr", cfg.Listen, "socket", cfg.Socket, "dev", cfg.Dev, "setup", cfg.Setup, "server", cfg.ServerName, "assistant", cfg.AssistantEnabled())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
	// ListenAndServe returns as soon as Shutdown starts; let requests in
	// flight (a snapshot or audit write) finish first.
	<-stopped
}
