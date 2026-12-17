package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
)

func main() {
	revision := flag.String("revision", "", "full source commit revision")
	flag.Parse()
	if err := run(*revision); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(revision string) error {
	s, err := api.LoadSnapshot(os.Stdin)
	if err != nil {
		return fmt.Errorf("invalid snapshot on stdin")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := history.Open(ctx, os.Getenv("OBSERVATORY_IMPORT_URL"))
	if err != nil {
		return fmt.Errorf("invalid PostgreSQL import configuration")
	}
	defer pool.Close()
	n, err := history.Import(ctx, pool, revision, s)
	if err != nil {
		return fmt.Errorf("history import failed; check the source revision, database access, and existing rows")
	}
	fmt.Printf("History import: %d inserted, %d skipped\n", n, len(s.Projects)-n)
	return nil
}
