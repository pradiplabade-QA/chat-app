package hub

import (
	"sync"

	"github.com/yourusername/chatapp/internal/models"
)

// roomSwitch is an internal request for a client to change rooms
type roomSwitch struct {
	client  *Client
	newRoom string
}

// Hub is the central coordinator for all rooms and connected clients.
// Most state mutation happens inside Run()'s single goroutine (driven by
// the register/unregister/broadcast/switchRoom channels), but room data
// is also read concurrently by HTTP handlers (GetRoomList), so all access
// to rooms/clientRoom/roomDescriptions goes through mu.
type Hub struct {
	// rooms maps room name -> set of clients in that room
	rooms map[string]map[*Client]bool

	// clientRoom is the hub's authoritative record of which room each
	// client currently belongs to (avoids reading/writing Client.Room
	// from multiple goroutines).
	clientRoom map[*Client]string

	// roomDescriptions holds metadata for predefined rooms
	roomDescriptions map[string]string

	register   chan *Client
	unregister chan *Client
	broadcast  chan models.Message
	switchRoom chan roomSwitch

	mu sync.RWMutex // protects read-only snapshot access from HTTP handlers
}

func NewHub() *Hub {
	h := &Hub{
		rooms:      make(map[string]map[*Client]bool),
		clientRoom: make(map[*Client]string),
		roomDescriptions: map[string]string{
			"general": "Open floor — talk about anything",
			"tech":    "Code, tools, and shipping things",
			"random":  "Off-topic and odd hours",
			"music":   "What's spinning right now",
			"gaming":  "Co-op, competitive, and complaints about patches",
		},
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan models.Message, 256),
		switchRoom: make(chan roomSwitch),
	}
	// Pre-create the default rooms so they show up immediately, even empty
	for name := range h.roomDescriptions {
		h.rooms[name] = make(map[*Client]bool)
	}
	return h
}

// Run is the hub's single-threaded event loop — all state mutation happens here
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.handleRegister(client)

		case client := <-h.unregister:
			h.handleUnregister(client)

		case msg := <-h.broadcast:
			h.handleBroadcast(msg)

		case sw := <-h.switchRoom:
			h.handleSwitchRoom(sw.client, sw.newRoom)
		}
	}
}

func (h *Hub) handleRegister(c *Client) {
	h.mu.Lock()
	h.clientRoom[c] = ""
	h.mu.Unlock()
	h.broadcastRoomList()
}

func (h *Hub) handleUnregister(c *Client) {
	h.mu.Lock()
	room := h.clientRoom[c]
	wasInRoom := false
	if room != "" {
		if clients, ok := h.rooms[room]; ok {
			if _, exists := clients[c]; exists {
				delete(clients, c)
				wasInRoom = true
			}
		}
	}
	delete(h.clientRoom, c)
	h.mu.Unlock()

	if wasInRoom {
		close(c.send)
		h.broadcastSystemMessage(room, c.Username+" left the room")
		h.broadcastUserList(room)
	} else {
		select {
		case <-c.send:
		default:
			close(c.send)
		}
	}
	h.broadcastRoomList()
}

func (h *Hub) handleBroadcast(msg models.Message) {
	// Resolve the sender's actual room from hub state — never trust
	// the room field the client sent, since c.Room is not safely
	// readable outside the hub goroutine.
	h.mu.RLock()
	room := h.findSenderRoomLocked(msg.Username)
	h.mu.RUnlock()
	if room == "" {
		return
	}
	msg.Room = room

	h.mu.Lock()
	defer h.mu.Unlock()
	clients, ok := h.rooms[room]
	if !ok {
		return
	}
	if msg.Type == models.TypeChat {
		msg.ID = generateID()
	}
	for client := range clients {
		select {
		case client.send <- msg:
		default:
			close(client.send)
			delete(clients, client)
		}
	}
}

// findSenderRoomLocked looks up which room a client (by username) currently
// belongs to. Caller must hold h.mu. Username is unique enough for this
// demo; a production system would carry the *Client reference directly
// in the broadcast/typing message instead of doing a username lookup.
func (h *Hub) findSenderRoomLocked(username string) string {
	for c, room := range h.clientRoom {
		if c.Username == username {
			return room
		}
	}
	return ""
}

func (h *Hub) handleSwitchRoom(c *Client, newRoom string) {
	if newRoom == "" {
		return
	}

	h.mu.Lock()
	oldRoom := h.clientRoom[c]

	// Remove from old room
	if oldRoom != "" {
		if clients, ok := h.rooms[oldRoom]; ok {
			delete(clients, c)
		}
	}

	// Add to new room
	if h.rooms[newRoom] == nil {
		h.rooms[newRoom] = make(map[*Client]bool)
	}
	if _, exists := h.roomDescriptions[newRoom]; !exists {
		h.roomDescriptions[newRoom] = "User-created frequency"
	}
	h.clientRoom[c] = newRoom
	h.rooms[newRoom][c] = true
	h.mu.Unlock()

	if oldRoom != "" {
		h.broadcastSystemMessage(oldRoom, c.Username+" left the room")
		h.broadcastUserList(oldRoom)
	}

	// Confirm join to the client themselves
	select {
	case c.send <- models.Message{
		Type:     models.TypeJoin,
		Room:     newRoom,
		Username: c.Username,
	}:
	default:
	}

	h.broadcastSystemMessage(newRoom, c.Username+" joined the room")
	h.broadcastUserList(newRoom)
	h.broadcastRoomList()
}

func (h *Hub) broadcastSystemMessage(room, content string) {
	h.mu.RLock()
	clients, ok := h.rooms[room]
	targets := make([]*Client, 0, len(clients))
	if ok {
		for client := range clients {
			targets = append(targets, client)
		}
	}
	h.mu.RUnlock()
	if !ok {
		return
	}
	msg := models.Message{
		Type:    models.TypeSystem,
		Room:    room,
		Content: content,
	}
	for _, client := range targets {
		select {
		case client.send <- msg:
		default:
		}
	}
}

func (h *Hub) broadcastUserList(room string) {
	h.mu.RLock()
	clients, ok := h.rooms[room]
	var users []models.UserInfo
	targets := make([]*Client, 0, len(clients))
	if ok {
		for client := range clients {
			users = append(users, models.UserInfo{Username: client.Username, Color: client.Color})
			targets = append(targets, client)
		}
	}
	h.mu.RUnlock()
	if !ok {
		return
	}
	msg := models.Message{
		Type:  models.TypeUserList,
		Room:  room,
		Users: users,
	}
	for _, client := range targets {
		select {
		case client.send <- msg:
		default:
		}
	}
}

// broadcastRoomList sends the updated room list (with live counts) to ALL connected clients
func (h *Hub) broadcastRoomList() {
	rooms := h.snapshotRoomList()
	msg := models.Message{Type: models.TypeRoomList, Rooms: rooms}

	h.mu.RLock()
	defer h.mu.RUnlock()
	seen := make(map[*Client]bool)
	for _, clients := range h.rooms {
		for client := range clients {
			if seen[client] {
				continue
			}
			seen[client] = true
			select {
			case client.send <- msg:
			default:
			}
		}
	}
}

func (h *Hub) snapshotRoomList() []models.RoomInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var rooms []models.RoomInfo
	for name, clients := range h.rooms {
		desc := h.roomDescriptions[name]
		rooms = append(rooms, models.RoomInfo{
			Name:        name,
			UserCount:   len(clients),
			Description: desc,
		})
	}
	return rooms
}

// Register exposes the register channel for the HTTP handler
func (h *Hub) Register(c *Client) { h.register <- c }

// Unregister exposes the unregister channel for the HTTP handler
func (h *Hub) Unregister(c *Client) { h.unregister <- c }

// GetRoomList returns a snapshot for REST API consumers
func (h *Hub) GetRoomList() []models.RoomInfo { return h.snapshotRoomList() }

var (
	idCounter int64
	idMu      sync.Mutex
)

func generateID() string {
	idMu.Lock()
	defer idMu.Unlock()
	idCounter++
	return "msg-" + itoa(idCounter)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
