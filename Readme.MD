# Frequency — Real-Time Group Chat in Go

A multi-room WebSocket chat server built with `gorilla/websocket`, plus a polished single-page frontend themed around tuning into radio "frequencies" (rooms). Multiple users can join rooms, switch between them, see who else is listening, and watch typing indicators — all live, no page reloads, no database required.

---

## 📁 Project Structure

```
chatapp/
├── cmd/
│   └── server/
│       └── main.go              # Entry point — wires hub + HTTP server
├── internal/
│   ├── models/
│   │   └── models.go             # WebSocket message envelope + types
│   ├── hub/
│   │   ├── hub.go                # Central hub: rooms, broadcast, presence
│   │   └── client.go             # Per-connection read/write pumps
│   └── handlers/
│       └── handlers.go           # WebSocket upgrade + REST endpoints
├── frontend/
│   └── index.html                # Full chat UI (vanilla JS, no build step)
├── go.mod
└── README.md
```

---

## 🚀 Quick Start

### Prerequisites
- Go 1.21+

### Run

```bash
cd chatapp
go mod tidy
go run ./cmd/server
```

Open **http://localhost:8080** in two or more browser tabs (or different browsers) to see live chat in action — pick different names and watch messages, typing indicators, and presence update instantly across tabs.

---

## 🧠 Architecture

```
┌──────────┐  WS connect   ┌──────────────────┐
│  Browser │ ────────────► │  HandleWebSocket  │
│  Tab #1  │                │  (HTTP handler)   │
└────┬─────┘                └─────────┬─────────┘
     │ ws://...                       │ creates
     ▼                                ▼
┌──────────────────────────────────────────────┐
│                    Client                      │
│   ReadPump()  ──┐              ┌── WritePump() │
│   (goroutine)    │              │  (goroutine)   │
└──────────────────┼──────────────┼───────────────┘
                    │              │
          broadcast/│              │ send chan
          switchRoom│              │ (per-client buffer)
                    ▼              │
            ┌───────────────┐      │
            │      Hub       │──────┘
            │  Run() loop    │
            │ (single goroutine,
            │  owns all room state,
            │  guarded by mutex for
            │  HTTP-handler reads)
            └───────────────┘
```

**Key design decisions:**

- **One hub, one source of truth.** Room membership (`clientRoom map[*Client]string`) lives entirely in the `Hub`, not on the `Client` struct. A client's own `ReadPump` goroutine never needs to read "what room am I in" — it just forwards chat/typing messages to the hub, and the hub resolves the sender's room itself. This avoids a classic concurrent-Go bug: reading a field from one goroutine while another goroutine mutates it.

- **Channels for control flow, mutex for read access.** The hub's `register`/`unregister`/`broadcast`/`switchRoom` channels serialize all room mutations through `Run()`. A `sync.RWMutex` additionally guards the underlying maps because the REST endpoint (`GET /api/rooms`) reads room state from a separate HTTP-handler goroutine.

- **Per-client send buffer.** Each `Client` has its own buffered `send chan models.Message` (256 deep). If a client's buffer fills up (slow consumer, dead connection), the hub drops that client rather than blocking the whole broadcast loop for everyone else.

- **Ping/pong keepalive.** `WritePump` sends a WebSocket ping every 54 seconds; the connection is considered dead if no pong arrives within 60 seconds, so stale connections get cleaned up automatically.

---

## 💬 WebSocket Protocol

Connect to `ws://localhost:8080/ws?username=YourName`.

All messages are JSON with a `type` field:

| Type | Direction | Purpose |
|------|-----------|---------|
| `join` | client → server | Switch to a room (creates it if it doesn't exist) |
| `chat` | both | A chat message |
| `typing` / `stop_typing` | both | Typing indicator |
| `system` | server → client | "X joined/left the room" notices |
| `user_list` | server → client | Full list of users currently in your room |
| `room_list` | server → client | All rooms + live user counts (sent to everyone) |

**Example — join a room:**
```json
{"type": "join", "room": "tech"}
```

**Example — send a chat message:**
```json
{"type": "chat", "content": "hey everyone"}
```
*(the server fills in `room`, `username`, `color`, `timestamp` — the client doesn't need to, and the server doesn't trust a client-supplied room for chat/typing)*

---

## 📡 REST API

| Method | Endpoint | Description |
|--------|----------|--------------|
| GET | `/api/rooms` | Current room list with live user counts |
| GET | `/api/check-username?username=foo` | Validate a username before connecting |
| WS | `/ws?username=foo` | Open the chat WebSocket connection |

---

## 🎨 Frontend

The UI leans into a "tuning into a live broadcast" concept:
- Each room is a **frequency** with its own dial indicator that pulses when there's activity
- Messages **arrive** with a brief fade/blur transition, like a signal locking in
- A dedicated presence rail shows who's currently listening in your room
- New rooms can be created on the fly from the sidebar — just type a name and hit tune in

No build step — it's a single `index.html` with vanilla JS, served directly by the Go binary's static file handler.

---

## 🔮 Extending the Project

- **Persistent history** — store messages in PostgreSQL/Redis so room history survives restarts and reconnects
- **Authentication** — replace the free-text username with real auth (JWT, OAuth)
- **Private/DM rooms** — extend the room model with access control
- **Message reactions & threads** — add fields to the `Message` model
- **File/image sharing** — add an upload endpoint and a `TypeFile` message type
- **Horizontal scaling** — back the hub with Redis pub/sub so multiple server instances can share room state
- **Rate limiting** — throttle `chat`/`typing` messages per client to prevent spam