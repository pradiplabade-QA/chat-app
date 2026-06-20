package handlers

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/pradiplabade-QA/chatapp/internal/hub"
)

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// userColors gives each new connection a deterministic-feeling but varied accent color
var userColors = []string{
	"#FF6B4A", "#2D5F4C", "#8B85C4", "#D4915D", "#4A8FE7",
	"#C2569C", "#5FA8A0", "#E0A93E", "#7B6BC4", "#4FA66B",
}

type Server struct {
	hub *hub.Hub
}

func NewServer(h *hub.Hub) *Server {
	return &Server{hub: h}
}

// HandleWebSocket upgrades the connection and starts the client's read/write pumps
func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.URL.Query().Get("username"))
	if username == "" {
		http.Error(w, "username is required", http.StatusBadRequest)
		return
	}
	if len(username) > 24 {
		username = username[:24]
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	color := userColors[rand.Intn(len(userColors))]
	client := hub.NewClient(s.hub, conn, username, color)

	s.hub.Register(client)

	go client.WritePump()
	go client.ReadPump()
}

// HandleRooms returns the current room list as JSON (used for initial page load)
func (s *Server) HandleRooms(w http.ResponseWriter, r *http.Request) {
	rooms := s.hub.GetRoomList()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"rooms": rooms})
}

// HandleCheckUsername is a lightweight helper endpoint (not strictly required,
// but useful if the frontend wants to validate before connecting)
func (s *Server) HandleCheckUsername(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.URL.Query().Get("username"))
	valid := len(username) > 0 && len(username) <= 24
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"valid": valid})
}
