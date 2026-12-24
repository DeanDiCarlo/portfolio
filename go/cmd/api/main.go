package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/DeanDiCarlo/portfolio/generated"
	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

func defaultAddress() string {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return net.JoinHostPort("127.0.0.1", port)
}

func loadSnapshot(path string) (observatory.Snapshot, error) {
	if path == "" {
		return api.LoadSnapshot(strings.NewReader(generated.Snapshot))
	}
	file, err := os.Open(path)
	if err != nil {
		return observatory.Snapshot{}, err
	}
	defer file.Close()
	return api.LoadSnapshot(file)
}

func main() {
	addr := flag.String("addr", defaultAddress(), "HTTP listen address")
	path := flag.String("snapshot", "", "override the embedded public snapshot file")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	snapshot, err := loadSnapshot(*path)
	if err != nil {
		slog.Error("load snapshot", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var opts api.Options
	if url := os.Getenv("OBSERVATORY_HISTORY_URL"); url != "" {
		pool, err := history.Open(ctx, url)
		if err != nil {
			opts.HistoryConfigInvalid = true
			slog.Warn("invalid PostgreSQL history configuration; history unavailable")
		} else {
			defer pool.Close()
			opts.History = func(ctx context.Context, slug string) ([]history.Entry, error) {
				return history.List(ctx, pool, slug)
			}
		}
	}

	server := &http.Server{
		Addr:              *addr,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		slog.Error("listen", "error", err)
		os.Exit(1)
	}
	slog.Info("Observatory API listening", "address", ln.Addr().String())
	if err := serveAPI(ctx, server, ln, 5*time.Second, snapshot, opts, loadPreviewOptions(os.Getenv)); err != nil {
		slog.Error("serve API", "error", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, server *http.Server, ln net.Listener, grace time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return err
	}
	err := <-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
