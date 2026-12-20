//go:build performance && !windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Measure the executable we actually ship, not the integration test binary.
func TestAPIStartup(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "api")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-buildvcs=false", "-o", binary, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if err := build.Run(); err != nil {
		t.Fatal("could not build the API baseline")
	}
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	for range 11 {
		times = append(times, timeToListen(t, binary))
	}
	slices.Sort(times)
	t.Logf("API baseline | binary_bytes=%d | starts=%d | median_start_to_listen_us=%d",
		info.Size(), len(times), times[len(times)/2].Microseconds())
}

func timeToListen(t *testing.T, binary string) time.Duration {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-addr", "127.0.0.1:0")
	cmd.Env = []string{"GOMAXPROCS=4"}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stderr)
	ok := scanner.Scan()
	elapsed := time.Since(start)
	var ready struct {
		Message string `json:"msg"`
	}
	if !ok || json.Unmarshal(scanner.Bytes(), &ready) != nil || ready.Message != "Observatory API listening" {
		cancel()
		_ = cmd.Wait()
		t.Fatal("API did not report a listening socket")
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		cancel()
		_ = cmd.Wait()
		t.Fatal("could not stop baseline process")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal("baseline process did not shut down cleanly")
	}
	return elapsed
}
