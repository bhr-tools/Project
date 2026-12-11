// Command server runs Project: the JSON API and the embedded web app.
package main

import (
	"flag"
	"log"

	"github.com/bhr-tools/kit/server"
	"github.com/bhr-tools/project/internal/api"
	"github.com/bhr-tools/project/internal/db"
	"github.com/bhr-tools/project/web"
)

// Each flag defaults to its environment variable (kit/server). "Today" is
// the day of the TZ environment variable.
func main() {
	cfg := server.Flags(9930, "project.db")
	flag.Parse()
	addr := cfg.Addr()

	store, err := db.Open(cfg.DBPath())
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()
	a, err := api.New(store, cfg.NoAuth)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("database %s", cfg.DBPath())
	server.Run("Project", addr, server.Handler(server.Options{API: a.Handler(), Web: web.Files, Ping: store.Ping, Offline: true, ReadOffline: true}))
}
