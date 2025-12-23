package signaling

import (
	"encoding/json"
	"log"
	"sync"
)

// Message types for signaling
const (
	TypeJoin      = "join"
	TypeOffer     = "offer"
	TypeAnswer    = "answer"
	TypeCandidate = "candidate"
	TypeLeave     = "leave"
	TypeUserInfo  = "user_info"
	TypeMute      = "mute"
)

// Message represents a signaling message
type Message struct {
	Type    string          `json:"type"`
	RoomID  string          `json:"roomId"`
	Payload json.RawMessage `json:"payload"`
}

// RoomManager manages multiple rooms and their clients
type RoomManager struct {
	Rooms map[string]map[*Client]bool
	SFU   any // We will use sfu.SFU here, but use any to avoid circular import if needed
	mu    sync.RWMutex
}

func NewRoomManager(serverSFU any) *RoomManager {
	return &RoomManager{
		Rooms: make(map[string]map[*Client]bool),
		SFU:   serverSFU,
	}
}

func (rm *RoomManager) JoinRoom(roomID string, client *Client) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	if _, ok := rm.Rooms[roomID]; !ok {
		rm.Rooms[roomID] = make(map[*Client]bool)
	}
	rm.Rooms[roomID][client] = true
	log.Printf("Client joined room: %s", roomID)
}

func (rm *RoomManager) LeaveRoom(roomID string, client *Client) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	if clients, ok := rm.Rooms[roomID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(rm.Rooms, roomID)
		}
	}
}

func (rm *RoomManager) Broadcast(roomID string, message []byte, exclude *Client) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	if clients, ok := rm.Rooms[roomID]; ok {
		for client := range clients {
			if client != exclude {
				select {
				case client.Send <- message:
				default:
					log.Printf("Skip broadcast to %s: buffer full", client.ID)
				}
			}
		}
	}
}

func (rm *RoomManager) Shutdown() {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	log.Println("Shutting down RoomManager and closing all connections...")
	for roomID, clients := range rm.Rooms {
		for client := range clients {
			log.Printf("Closing connection for client %s in room %s", client.ID, roomID)
			close(client.Send)
			if client.Conn != nil {
				client.Conn.Close()
			}
		}
		delete(rm.Rooms, roomID)
	}
}
