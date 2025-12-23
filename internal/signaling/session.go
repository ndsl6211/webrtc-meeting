package signaling

import (
	"encoding/json"
	"log"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/mashu/meeting-sfu/internal/sfu"
	"github.com/pion/webrtc/v3"
)

// Client represents a connected peer
type Client struct {
	ID    string
	Name  string
	Muted bool
	Conn  *websocket.Conn
	Send  chan []byte
}

// Session represents a single Peer-to-Server connection session
type Session struct {
	Client        *Client
	RoomManager   *RoomManager
	SFU           *sfu.SFU
	PeerConn      *webrtc.PeerConnection
	CurrentRoomID string

	negotiationPending bool
	negotiationMu      sync.Mutex
}

func NewSession(client *Client, rm *RoomManager) *Session {
	return &Session{
		Client:      client,
		RoomManager: rm,
		SFU:         rm.SFU.(*sfu.SFU),
	}
}

// WritePump handles sending messages from the server to the client
func (s *Session) WritePump() {
	defer s.Client.Conn.Close()

	for message := range s.Client.Send {
		err := s.Client.Conn.WriteMessage(websocket.TextMessage, message)
		if err != nil {
			log.Printf("Write error for %s: %v", s.Client.ID, err)
			break
		}
	}
}

// ReadPump handles receiving messages from the client
func (s *Session) ReadPump() {
	defer s.Close()

	for {
		_, message, err := s.Client.Conn.ReadMessage()
		if err != nil {
			log.Printf("Read error for %s: %v", s.Client.ID, err)
			break
		}

		var msg Message
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("Unmarshal error for %s: %v", s.Client.ID, err)
			continue
		}

		s.Dispatch(msg)
	}
}

// Close cleans up terminal session resources
func (s *Session) Close() {
	log.Printf("Cleaning up session for %s", s.Client.ID)
	if s.PeerConn != nil {
		s.PeerConn.Close()
	}

	if s.CurrentRoomID != "" {
		s.SFU.RemovePeer(s.CurrentRoomID, s.Client.ID)
		s.RoomManager.LeaveRoom(s.CurrentRoomID, s.Client)

		// Notify others
		leavePayload, _ := json.Marshal(s.Client.ID)
		leaveMsg := Message{
			Type:    TypeLeave,
			RoomID:  s.CurrentRoomID,
			Payload: leavePayload,
		}
		data, _ := json.Marshal(leaveMsg)
		s.RoomManager.Broadcast(s.CurrentRoomID, data, s.Client)
	}
	s.Client.Conn.Close()
}
