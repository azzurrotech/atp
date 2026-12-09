// atp — Azzurro Technology Ports.
//
// A single-entry-point redirector for services running on localhost:
// GET /PORT/PATH is answered with a redirect to http://localhost:PORT/PATH.
// Built exclusively with the Go standard library.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/azzurrotech/atp/internal/config"
	"github.com/azzurrotech/atp/internal/server"
)

// version is stamped at build time: -ldflags "-X main.version=...".
var version = "1.0.0"

func main() {
	log.SetPrefix("atp: ")
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	var (
		configPath  string
		printConfig bool
		showVersion bool
	)
	flag.StringVar(&configPath, "config", "",
		"path to the JSON config file (default: $XDG_CONFIG_HOME/atp/config.json or ~/.config/atp/config.json)")
	flag.BoolVar(&printConfig, "print-config", false,
		"print a fully-populated default configuration to stdout and exit")
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
	flag.Parse()

	if showVersion {
		fmt.Println("atp", version)
		return
	}

	if printConfig {
		out, err := json.MarshalIndent(config.Default(), "", "  ")
		if err != nil {
			log.Fatalf("encoding default config: %v", err)
		}
		fmt.Println(string(out))
		return
	}

	path, cfg, err := config.LoadOrGenerate(configPath)
	if err != nil {
		log.Fatal(err)
	}
	if path == "" {
		log.Printf("using in-memory default configuration (v%s)", version)
	} else {
		log.Printf("using configuration %s (v%s)", path, version)
	}

	srv, err := server.New(cfg, version)
	if err != nil {
		log.Fatal(err)
	}

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	// Listen in a goroutine so the main goroutine can wait for signals.
	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on http://%s", cfg.Listen)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case sig := <-stop:
		log.Printf("received %s, shutting down…", sig)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Print("stopped")
}
