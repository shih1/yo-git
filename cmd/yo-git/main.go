package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"yo-git/internal/server"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("YO_GIT_ADDR", ":3000"), "HTTP listen address")
	dataDir := flag.String("data", envOr("YO_GIT_DATA_DIR", "./data"), "Data directory for bare Git repos and metadata")
	publicURL := flag.String("public-url", envOr("YO_GIT_PUBLIC_URL", "http://localhost:3000"), "Public base URL for clone commands")
	defaultOwner := flag.String("owner", envOr("YO_GIT_DEFAULT_OWNER", "yoshih"), "Default repository owner handle")
	flag.Parse()

	srv, err := server.New(server.Config{
		DataDir:      *dataDir,
		PublicURL:    *publicURL,
		DefaultOwner: *defaultOwner,
	})
	if err != nil {
		log.Fatalf("init yo-git server: %v", err)
	}

	log.Printf("yo-git listening on %s (public: %s, data: %s)", *addr, *publicURL, *dataDir)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
