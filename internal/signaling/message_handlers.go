package signaling

import (
	"encoding/json"
	"log"

	"github.com/pion/webrtc/v3"
	"github.com/spf13/viper"
)

// Dispatch routes messages to their specific handlers
func (s *Session) Dispatch(msg Message) {
	switch msg.Type {
	case TypeJoin:
		s.handleJoin(msg)
	case TypeOffer:
		s.handleOffer(msg)
	case TypeAnswer:
		s.handleAnswer(msg)
	case TypeCandidate:
		s.handleCandidate(msg)
	case TypeMute:
		s.handleMute(msg)
	default:
		log.Printf("Unknown message type: %s", msg.Type)
	}
}

func (s *Session) handleJoin(msg Message) {
	s.CurrentRoomID = msg.RoomID

	var joinPayload struct {
		UserName string `json:"userName"`
		Muted    bool   `json:"muted"`
	}
	if err := json.Unmarshal(msg.Payload, &joinPayload); err == nil {
		if joinPayload.UserName != "" {
			s.Client.Name = joinPayload.UserName
		} else {
			s.Client.Name = "Guest " + s.Client.ID[:4]
		}
		s.Client.Muted = joinPayload.Muted
	} else {
		s.Client.Name = "Guest " + s.Client.ID[:4]
	}

	stunServer := viper.GetString("STUN_SERVER")
	if stunServer == "" {
		stunServer = "stun:stun.l.google.com:19302"
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{URLs: []string{stunServer}},
		},
	})
	if err != nil {
		log.Printf("Failed to create PC for %s: %v", s.Client.ID, err)
		return
	}
	s.PeerConn = pc

	pc.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		s.SFU.BroadcastTrack(s.CurrentRoomID, s.Client.ID, track)
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		payload, _ := json.Marshal(c.ToJSON())
		candidateMsg := Message{
			Type:    TypeCandidate,
			RoomID:  s.CurrentRoomID,
			Payload: payload,
		}
		data, _ := json.Marshal(candidateMsg)
		s.Client.Send <- data
	})

	pc.OnSignalingStateChange(func(state webrtc.SignalingState) {
		if state == webrtc.SignalingStateStable {
			s.doNegotiation(false)
		}
	})

	sfuPeer := s.SFU.AddPeer(s.CurrentRoomID, s.Client.ID, pc)
	sfuPeer.OnNegotiationNeeded = func() {
		s.doNegotiation(true)
	}

	s.RoomManager.JoinRoom(s.CurrentRoomID, s.Client)

	// Broadcast new user info
	infoPayload, _ := json.Marshal(map[string]interface{}{
		"id":    s.Client.ID,
		"name":  s.Client.Name,
		"muted": s.Client.Muted,
	})
	infoMsg := Message{Type: TypeUserInfo, RoomID: s.CurrentRoomID, Payload: infoPayload}
	data, _ := json.Marshal(infoMsg)
	s.RoomManager.Broadcast(s.CurrentRoomID, data, s.Client)

	// Send existing users to new user
	s.RoomManager.mu.RLock()
	if clients, ok := s.RoomManager.Rooms[s.CurrentRoomID]; ok {
		for c := range clients {
			if c.ID == s.Client.ID {
				continue
			}
			existingPayload, _ := json.Marshal(map[string]interface{}{
				"id":    c.ID,
				"name":  c.Name,
				"muted": c.Muted,
			})
			existingMsg := Message{Type: TypeUserInfo, RoomID: s.CurrentRoomID, Payload: existingPayload}
			data, _ := json.Marshal(existingMsg)
			s.Client.Send <- data
		}
	}
	s.RoomManager.mu.RUnlock()
}

func (s *Session) handleOffer(msg Message) {
	if s.PeerConn == nil {
		return
	}
	var offer webrtc.SessionDescription
	if err := json.Unmarshal(msg.Payload, &offer); err != nil {
		return
	}

	if err := s.PeerConn.SetRemoteDescription(offer); err != nil {
		log.Printf("SetRemoteDescription error for %s: %v", s.Client.ID, err)
		return
	}

	answer, err := s.PeerConn.CreateAnswer(nil)
	if err != nil {
		return
	}

	if err := s.PeerConn.SetLocalDescription(answer); err != nil {
		return
	}

	payload, _ := json.Marshal(answer)
	answerMsg := Message{Type: TypeAnswer, RoomID: s.CurrentRoomID, Payload: payload}
	data, _ := json.Marshal(answerMsg)
	s.Client.Send <- data
}

func (s *Session) handleAnswer(msg Message) {
	if s.PeerConn == nil {
		return
	}
	var answer webrtc.SessionDescription
	if err := json.Unmarshal(msg.Payload, &answer); err != nil {
		return
	}
	if err := s.PeerConn.SetRemoteDescription(answer); err != nil {
		log.Printf("SetRemoteDescription error for %s: %v", s.Client.ID, err)
	}
}

func (s *Session) handleCandidate(msg Message) {
	if s.PeerConn == nil {
		return
	}
	var candidate webrtc.ICECandidateInit
	if err := json.Unmarshal(msg.Payload, &candidate); err != nil {
		return
	}
	s.PeerConn.AddICECandidate(candidate)
}

func (s *Session) handleMute(msg Message) {
	var muteData map[string]interface{}
	if err := json.Unmarshal(msg.Payload, &muteData); err == nil {
		if muted, ok := muteData["muted"].(bool); ok {
			s.Client.Muted = muted
		}
		muteData["id"] = s.Client.ID
		newPayload, _ := json.Marshal(muteData)
		outMsg := Message{Type: TypeMute, RoomID: s.CurrentRoomID, Payload: newPayload}
		data, _ := json.Marshal(outMsg)
		s.RoomManager.Broadcast(s.CurrentRoomID, data, s.Client)
	}
}

func (s *Session) doNegotiation(force bool) {
	s.negotiationMu.Lock()
	defer s.negotiationMu.Unlock()

	if s.PeerConn == nil {
		return
	}

	if s.PeerConn.SignalingState() != webrtc.SignalingStateStable {
		s.negotiationPending = true
		return
	}

	if !force && !s.negotiationPending {
		return
	}

	offer, err := s.PeerConn.CreateOffer(nil)
	if err != nil {
		return
	}

	if err := s.PeerConn.SetLocalDescription(offer); err != nil {
		return
	}

	payload, _ := json.Marshal(offer)
	negotiationMsg := Message{Type: TypeOffer, RoomID: s.CurrentRoomID, Payload: payload}
	data, _ := json.Marshal(negotiationMsg)
	s.Client.Send <- data
	s.negotiationPending = false
}
