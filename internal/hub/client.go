package hub

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yourusername/chatapp/internal/models"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 4096
)

// Client represents a single connected WebSocket user.
// Room membership is tracked by the Hub (in its mutex-guarded clientRoom
// map), not here, since reading it from this client's own goroutine
// while the hub mutates it elsewhere would be a data race.
type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan models.Message
	Username string
	Color    string
}

func NewClient(h *Hub, conn *websocket.Conn, username, color string) *Client {
	return &Client{
		hub:      h,
		conn:     conn,
		send:     make(chan models.Message, 256),
		Username: username,
		Color:    color,
	}
}

// ReadPump reads incoming messages from the WebSocket connection
func (c *Client) ReadPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		var msg models.Message
		err := c.conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("websocket error: %v", err)
			}
			break
		}

		msg.Username = c.Username
		msg.Color = c.Color
		msg.Timestamp = time.Now()

		switch msg.Type {
		case models.TypeChat, models.TypeTyping, models.TypeStopTyping:
			// The hub resolves the sender's actual room itself (it's the
			// authority on client->room mapping), so we don't set msg.Room here.
			c.hub.broadcast <- msg
		case models.TypeJoin:
			c.hub.switchRoom <- roomSwitch{client: c, newRoom: msg.Room}
		}
	}
}

// WritePump writes outgoing messages to the WebSocket connection
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
