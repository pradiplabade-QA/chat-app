package models

import "time"

// MessageType identifies the kind of WebSocket message being sent
type MessageType string

const (
	TypeChat       MessageType = "chat"        // a regular chat message
	TypeJoin       MessageType = "join"        // user joined a room
	TypeLeave      MessageType = "leave"       // user left a room
	TypeUserList   MessageType = "user_list"   // updated list of users in room
	TypeTyping     MessageType = "typing"      // user is typing
	TypeStopTyping MessageType = "stop_typing" // user stopped typing
	TypeRoomList   MessageType = "room_list"   // updated list of available rooms
	TypeError      MessageType = "error"       // error notification
	TypeSystem     MessageType = "system"      // system message (e.g. "X joined")
)

// Message is the envelope sent over WebSocket in both directions
type Message struct {
	Type      MessageType `json:"type"`
	Room      string      `json:"room,omitempty"`
	Username  string      `json:"username,omitempty"`
	Content   string      `json:"content,omitempty"`
	Color     string      `json:"color,omitempty"`
	Timestamp time.Time   `json:"timestamp,omitempty"`
	Users     []UserInfo  `json:"users,omitempty"`
	Rooms     []RoomInfo  `json:"rooms,omitempty"`
	ID        string      `json:"id,omitempty"`
}

// UserInfo is the public-facing representation of a connected user
type UserInfo struct {
	Username string `json:"username"`
	Color    string `json:"color"`
}

// RoomInfo describes a chat room and its live stats
type RoomInfo struct {
	Name        string `json:"name"`
	UserCount   int    `json:"user_count"`
	Description string `json:"description"`
}
