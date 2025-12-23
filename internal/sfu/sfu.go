package sfu

import (
	"log"
	"sync"

	"github.com/pion/webrtc/v3"
)

// Peer represents a WebRTC participant
type Peer struct {
	ID                  string
	PC                  *webrtc.PeerConnection
	TrackLock           sync.RWMutex
	PublishedTrack      *webrtc.TrackLocalStaticRTP
	Senders             map[string]*webrtc.RTPSender // key: senderID
	OnNegotiationNeeded func()
}

// SFU handles multiple rooms and their media forwarding
type SFU struct {
	mu    sync.RWMutex
	Rooms map[string]map[string]*Peer
}

func NewSFU() *SFU {
	return &SFU{
		Rooms: make(map[string]map[string]*Peer),
	}
}

// AddPeer adds a new peer to a room and sends existing tracks to it
func (s *SFU) AddPeer(roomID string, peerID string, pc *webrtc.PeerConnection) *Peer {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.Rooms[roomID]; !ok {
		s.Rooms[roomID] = make(map[string]*Peer)
	}

	peer := &Peer{
		ID:      peerID,
		PC:      pc,
		Senders: make(map[string]*webrtc.RTPSender),
	}

	// Before adding the new peer, let's give them all existing tracks in the room.
	// This is known as "Late Joiner Support", allowing new users to hear everyone
	// who is already in the room.
	for _, otherPeer := range s.Rooms[roomID] {
		otherPeer.TrackLock.RLock()
		if otherPeer.PublishedTrack != nil {
			// AddTrack creates a Sender for this peer to receive the other Peer's track.
			if sender, err := pc.AddTrack(otherPeer.PublishedTrack); err == nil {
				peer.Senders[otherPeer.ID] = sender
			} else {
				log.Printf("Failed to add existing track to new peer: %v", err)
			}
		}
		otherPeer.TrackLock.RUnlock()
	}

	s.Rooms[roomID][peerID] = peer
	log.Printf("Peer %s added to room %s", peerID, roomID)
	return peer
}

// RemovePeer removes a peer from a room and cleans up their tracks from other peers
func (s *SFU) RemovePeer(roomID string, peerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if peers, ok := s.Rooms[roomID]; ok {
		// 1. Remove this peer's track from everyone else's PC
		for _, otherPeer := range peers {
			if otherPeer.ID == peerID {
				continue
			}
			otherPeer.TrackLock.Lock()
			if sender, exists := otherPeer.Senders[peerID]; exists {
				log.Printf("Removing track of %s from %s", peerID, otherPeer.ID)
				if err := otherPeer.PC.RemoveTrack(sender); err == nil {
					delete(otherPeer.Senders, peerID)
					// Trigger renegotiation for the other peer
					if otherPeer.OnNegotiationNeeded != nil {
						otherPeer.OnNegotiationNeeded()
					}
				} else {
					log.Printf("Failed to remove track: %v", err)
				}
			}
			otherPeer.TrackLock.Unlock()
		}

		// 2. Remove the peer from the room
		delete(peers, peerID)
		if len(peers) == 0 {
			delete(s.Rooms, roomID)
		}
		log.Printf("Peer %s removed from room %s and tracks cleaned up", peerID, roomID)
	}
}

// BroadcastTrack sends a track to all other peers in the room
func (s *SFU) BroadcastTrack(roomID string, senderID string, track *webrtc.TrackRemote) {
	s.mu.RLock()
	peers, ok := s.Rooms[roomID]
	s.mu.RUnlock()

	if !ok {
		return
	}

	// Create a local track (TrackLocalStaticRTP) that acts as a buffer.
	// We read data from the sender's remote track and write it to this local track,
	// which is then shared with everyone else.
	localTrack, err := webrtc.NewTrackLocalStaticRTP(track.Codec().RTPCodecCapability, track.ID(), senderID)
	if err != nil {
		log.Printf("Failed to create local track: %v", err)
		return
	}

	// Store this track in the sender's peer object so late joiners can get it later.
	s.mu.RLock()
	if sender, ok := peers[senderID]; ok {
		sender.TrackLock.Lock()
		sender.PublishedTrack = localTrack
		sender.TrackLock.Unlock()
	}
	s.mu.RUnlock()

	// Read RTP packets from the remote track and push them to the local track.
	// This goroutine runs for as long as the track is active.
	go func() {
		for {
			rtp, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			if err := localTrack.WriteRTP(rtp); err != nil {
				return
			}
		}
	}()

	// Add this track to all other peers
	s.mu.RLock()
	defer s.mu.RUnlock()
	for pID, peer := range peers {
		if pID == senderID {
			continue
		}

		log.Printf("Broadcasting track from %s to %s", senderID, pID)
		if sender, err := peer.PC.AddTrack(localTrack); err == nil {
			peer.Senders[senderID] = sender
		} else {
			log.Printf("Failed to add track to peer %s: %v", pID, err)
		}

		// Trigger renegotiation so the client knows a new track has been added
		if peer.OnNegotiationNeeded != nil {
			peer.OnNegotiationNeeded()
		}
	}
}
