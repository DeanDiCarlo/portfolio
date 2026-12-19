package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultAddress(t *testing.T) {
	t.Setenv("PORT", "")
	if addr := defaultAddress(); addr != "127.0.0.1:8080" {
		t.Errorf("address without PORT = %q", addr)
	}
	t.Setenv("PORT", "3210")
	if addr := defaultAddress(); addr != "127.0.0.1:3210" {
		t.Errorf("address with PORT = %q", addr)
	}
}

func TestLoadSnapshot(t *testing.T) {
	snapshot, err := loadSnapshot("")
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Projects) == 0 {
		t.Fatal("embedded snapshot has no projects")
	}
	if _, err := loadSnapshot(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing override error = %v, want file not found", err)
	}
}

func TestServeShutdown(t *testing.T) {
	for _, force := range []bool{false, true} {
		name := "drain"
		if force {
			name = "force close"
		}
		t.Run(name, func(t *testing.T) {
			entered, draining, release := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
			defer close(release)
			handlerDone := make(chan error, 1)
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(entered)
				select {
				case <-release:
					_, _ = io.WriteString(w, "finished")
					handlerDone <- nil
				case <-r.Context().Done():
					handlerDone <- r.Context().Err()
				}
			})}
			t.Cleanup(func() { _ = server.Close() })
			server.RegisterOnShutdown(func() { close(draining) })
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = ln.Close() })
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			grace := 2 * time.Second
			if force {
				grace = 100 * time.Millisecond
			}
			serving := make(chan error, 1)
			go func() { serving <- serve(ctx, server, ln, grace) }()
			response := make(chan struct {
				status int
				body   string
				err    error
			}, 1)
			client := &http.Client{Timeout: 3 * time.Second}
			go func() {
				result := struct {
					status int
					body   string
					err    error
				}{}
				resp, err := client.Get("http://" + ln.Addr().String())
				if err != nil {
					result.err = err
				} else {
					defer resp.Body.Close()
					body, err := io.ReadAll(resp.Body)
					result.status, result.body, result.err = resp.StatusCode, string(body), err
				}
				response <- result
			}()

			await(t, entered)
			cancel()
			await(t, draining)
			if !force {
				release <- struct{}{}
			}
			serveErr := await(t, serving)
			handlerErr := await(t, handlerDone)
			got := await(t, response)
			if force {
				if !errors.Is(serveErr, context.DeadlineExceeded) || !errors.Is(handlerErr, context.Canceled) || got.err == nil {
					t.Fatalf("serve=%v handler=%v response=%+v", serveErr, handlerErr, got)
				}
			} else if serveErr != nil || handlerErr != nil || got.err != nil || got.status != 200 || got.body != "finished" {
				t.Fatalf("serve=%v handler=%v response=%+v", serveErr, handlerErr, got)
			}
		})
	}
}

func await[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for server test signal")
		var zero T
		return zero
	}
}
