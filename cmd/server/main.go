package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gorilla/mux"
	"github.com/pradiplabade-QA/chatapp/internal/handlers"
	"github.com/pradiplabade-QA/chatapp/internal/hub"
	"github.com/rs/cors"
)

func main() {
	logger := log.New(os.Stdout, "[CHAT] ", log.LstdFlags)

	// ── Core hub ──────────────────────────────────────────────────────────
	h := hub.NewHub()
	go h.Run()

	srv := handlers.NewServer(h)

	// ── Router ────────────────────────────────────────────────────────────
	r := mux.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			logger.Printf("[%s] %s", req.Method, req.RequestURI)
			next.ServeHTTP(w, req)
		})
	})

	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/rooms", srv.HandleRooms).Methods("GET")
	api.HandleFunc("/check-username", srv.HandleCheckUsername).Methods("GET")
	r.HandleFunc("/ws", srv.HandleWebSocket)

	// Serve frontend
	r.PathPrefix("/").Handler(http.FileServer(http.Dir("./frontend")))

	c := cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type"},
	})

	port := "8080"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	fmt.Printf(`
╔═══════════════════════════════════════════════╗
║         FREQUENCY — Real-Time Group Chat       ║
╠═══════════════════════════════════════════════╣
║  Open:       http://localhost:%s             ║
║  WebSocket:  ws://localhost:%s/ws            ║
║  Rooms API:  http://localhost:%s/api/rooms   ║
╠═══════════════════════════════════════════════╣
║  Default rooms: general, tech, random,        ║
║                 music, gaming                  ║
║  Open multiple browser tabs to test live chat  ║
╚═══════════════════════════════════════════════╝

`, port, port, port)

	logger.Fatal(http.ListenAndServe(":"+port, c.Handler(r)))
}
