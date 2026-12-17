package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/api"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	path := flag.String("snapshot", "../generated/observatory.json", "path to the public snapshot")
	flag.Parse()

	file, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	snapshot, loadErr := api.LoadSnapshot(file)
	closeErr := file.Close()
	if loadErr != nil {
		log.Fatalf("load %s: %v", *path, loadErr)
	}
	if closeErr != nil {
		log.Fatalf("close %s: %v", *path, closeErr)
	}

	server := &http.Server{
		Addr: *addr, Handler: api.NewHandler(snapshot),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Observatory API listening on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
