import { useState, useEffect, useRef } from 'react';
import './App.css';
import { useWebRTC } from './useWebRTC';
import { useAudioLevel } from './useAudioLevel';

// ParticipantTile component to handle consistent rendering
const ParticipantTile = ({ 
  stream, 
  name, 
  isAudioSourceOn, 
  isLocal = false, 
  isMicOn = true 
}: { 
  stream: MediaStream | null; 
  name: string; 
  isAudioSourceOn: boolean;
  isLocal?: boolean;
  isMicOn?: boolean;
}) => {
  const audioRef = useRef<HTMLAudioElement>(null);
  // For local user, we check mic status. For remote, we check if sound is on globally.
  const isSpeaking = useAudioLevel(stream, isLocal ? isMicOn : isAudioSourceOn);

  useEffect(() => {
    // Only remote streams need to be set into an <audio> element to be heard
    if (audioRef.current && stream && !isLocal) {
      audioRef.current.srcObject = stream;
    }
  }, [stream, isLocal]);

  return (
    <div className={`participant-tile ${isLocal ? 'local' : ''} ${isSpeaking ? 'speaking' : ''}`}>
      <div className="avatar-placeholder" style={isLocal ? { backgroundColor: '#8ab4f8', color: '#202124' } : {}}>
        {name ? name.slice(0, 2).toUpperCase() : '??'}
      </div>
      <div className="participant-info">
        {name} {isLocal ? '(You)' : ''} {!isMicOn ? ' 🔇' : ''}
      </div>
      {!isLocal && (
        <audio 
          ref={audioRef} 
          autoPlay 
          muted={!isAudioSourceOn} 
          style={{ display: 'none' }} 
        />
      )}
    </div>
  );
};

function App() {
  const [joined, setJoined] = useState(false);
  const [roomId, setRoomId] = useState('test-room');
  const [username, setUsername] = useState('');
  const { 
    localStream, 
    remoteStreams, 
    userNames, 
    mutedUsers,
    isMicOn, 
    isSoundOn, 
    toggleMic, 
    toggleSound,
    wsStatus 
  } = useWebRTC(joined ? roomId : '', username);

  // Sync joined state with wsStatus if needed, but avoid sync setState which triggers a warning.
  // The current UI already handles wsStatus !== 'connected' by showing the JoinContainer.
  useEffect(() => {
    if (wsStatus === 'error') {
      console.warn('WebSocket error detected, staying on join screen.');
    }
  }, [wsStatus]);

  return (
    <div className="App">
      {(!joined || wsStatus !== 'connected') ? (
        <div className="join-container">
          <h1>WebRTC Meeting</h1>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <input
              type="text"
              placeholder="Your Name"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              style={{ padding: '12px 20px', borderRadius: '8px', border: '1px solid #5f6368', background: '#3c4043', color: 'white' }}
            />
            <input
              type="text"
              placeholder="Room ID"
              value={roomId}
              onChange={(e) => setRoomId(e.target.value)}
            />
          </div>
          <button 
            className="btn-primary" 
            onClick={() => setJoined(true)}
            disabled={!username.trim() || wsStatus === 'connecting'}
            style={{ opacity: (!username.trim() || wsStatus === 'connecting') ? 0.5 : 1 }}
          >
            {wsStatus === 'connecting' ? 'Connecting...' : 'Join Meeting'}
          </button>
        </div>
      ) : (
        <div className="room-container">
          <header className="meeting-header" style={{ padding: '10px 24px', fontSize: '0.9rem', color: '#9aa0a6' }}>
            {roomId} | {remoteStreams.size + 1} participants
          </header>

          <main className="participants-grid">
            {/* Local participant */}
            <ParticipantTile 
              stream={localStream} 
              name={username} 
              isAudioSourceOn={true} 
              isLocal={true} 
              isMicOn={isMicOn}
            />

            {/* Remote participants */}
            {Array.from(remoteStreams.values()).map((stream) => (
              <ParticipantTile 
                key={stream.id} 
                stream={stream} 
                name={userNames.get(stream.id) || 'Guest'} 
                isAudioSourceOn={isSoundOn} 
                isMicOn={!mutedUsers.get(stream.id)}
              />
            ))}
          </main>

          <footer className="control-bar">
            <div className="controls-left" style={{ width: '200px' }}>
              {new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
            </div>

            <div className="controls-center">
              <button 
                className={`control-btn ${isMicOn ? '' : 'off'}`} 
                onClick={toggleMic}
                title={isMicOn ? 'Mute Microphone' : 'Unmute Microphone'}
              >
                {isMicOn ? '🎤' : '🎙️'}
              </button>
              <button 
                className={`control-btn ${isSoundOn ? '' : 'off'}`} 
                onClick={toggleSound}
                title={isSoundOn ? 'Mute Sound' : 'Unmute Sound'}
              >
                {isSoundOn ? '🔊' : '🔇'}
              </button>
              <button 
                className="control-btn leave" 
                onClick={() => setJoined(false)}
                title="Leave Meeting"
              >
                📞
              </button>
            </div>

            <div className="controls-right" style={{ width: '200px', display: 'flex', justifyContent: 'flex-end' }}>
              <button className="control-btn" style={{ border: 'none', background: 'transparent' }}>
                ℹ️
              </button>
            </div>
          </footer>
        </div>
      )}
    </div>
  );
}

export default App;
