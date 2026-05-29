package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"secrethitler/internal/game"
	"secrethitler/internal/server"
)

//go:embed static
var staticFS embed.FS

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	hub := game.NewHub()
	srv := server.New(hub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", srv.Root)
	mux.HandleFunc("GET /room/{id}", srv.RoomPage)
	mux.HandleFunc("GET /room/{id}/ws", srv.WS)

	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))

	log.Printf("Secret Personas listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
