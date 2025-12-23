package signaling

import (
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Handler handles WebSocket connections
func Handler(rm *RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("Upgrade error: %v", err)
			return
		}

		client := &Client{
			ID:   uuid.New().String(),
			Conn: conn,
			Send: make(chan []byte, 256),
		}

		// Initialize session
		session := NewSession(client, rm)

		// 1. Start the write pump in a new goroutine (Asynchronous)
		// This handles sending messages from the server to the client.
		go session.WritePump()

		// 2. Start the read pump in the main handler goroutine (Synchronous)
		// This blocks until the connection is closed.
		session.ReadPump()
	}
}
