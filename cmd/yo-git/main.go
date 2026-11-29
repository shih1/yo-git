package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"

	"yo-git/internal/cli"
	"yo-git/internal/server"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("YO_GIT_ADDR", ":3000"), "HTTP listen address")
	dataDir := fs.String("data", envOr("YO_GIT_DATA_DIR", "./data"), "Data directory for bare Git repos and metadata")
	publicURL := fs.String("public-url", envOr("YO_GIT_PUBLIC_URL", "http://localhost:3000"), "Public base URL for clone commands")
	defaultOwner := fs.String("owner", envOr("YO_GIT_DEFAULT_OWNER", "yoshih"), "Default repository owner handle")
	_ = fs.Parse(args)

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

func main() {
	args := os.Args[1:]
	// Backward compatibility: `yo-git` with server flags or `yo-git serve ...` starts the server.
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			os.Exit(cli.Run(args))
		}
		runServe(args)
		return
	}
	if args[0] == "serve" {
		runServe(args[1:])
		return
	}
	os.Exit(cli.Run(args))
}
