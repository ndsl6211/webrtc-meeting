import { useState, useEffect, useRef } from 'react';

export const useWebRTC = (roomId: string, username: string) => {
  const [remoteStreams, setRemoteStreams] = useState<Map<string, MediaStream>>(new Map());
  const [userNames, setUserNames] = useState<Map<string, string>>(new Map());
  const [mutedUsers, setMutedUsers] = useState<Map<string, boolean>>(new Map());
  const [localStream, setLocalStream] = useState<MediaStream | null>(null);
  const [isMicOn, setIsMicOn] = useState(true);
  const [isSoundOn, setIsSoundOn] = useState(true);
  const [wsStatus, setWsStatus] = useState<'idle' | 'connecting' | 'connected' | 'error'>(
    roomId ? 'connecting' : 'idle'
  );
  
  const wsRef = useRef<WebSocket | null>(null);
  const pcRef = useRef<RTCPeerConnection | null>(null);
  const localStreamRef = useRef<MediaStream | null>(null);

  useEffect(() => {
    if (!roomId) return;

    // 1. 初始化 WebSocket (信令伺服器)
    const wsUrl = import.meta.env.VITE_WS_URL || `ws://${window.location.hostname}:8000/ws`;
    const ws = new WebSocket(wsUrl);
    wsRef.current = ws;

    ws.onopen = () => {
      console.log('WebSocket connected');
      setWsStatus('connected');
      ws.send(JSON.stringify({ 
        type: 'join', 
        roomId: roomId,
        payload: { 
          userName: username,
          muted: !isMicOn
        }
      }));
    };

    ws.onerror = (error) => {
      console.error('WebSocket Error:', error);
      setWsStatus('error');
      alert("連線失敗。請檢查後端伺服器是否正常啟動，或檢查 WSS URL 設定是否正確。");
    };

    ws.onclose = (event) => {
      console.log('WebSocket closed:', event.code, event.reason);
      if (event.code === 1006) {
        console.warn('WebSocket closed abnormally. This often happens due to TLS/Certificate issues.');
      }
    };

    ws.onmessage = async (event) => {
      try {
        const msg = JSON.parse(event.data);
        switch (msg.type) {
          case 'user_info':
            console.log('Received User Info:', msg.payload);
            setUserNames((prev) => {
              const newMap = new Map(prev);
              newMap.set(msg.payload.id, msg.payload.name);
              return newMap;
            });
            if (msg.payload.muted !== undefined) {
              setMutedUsers((prev) => {
                const newMap = new Map(prev);
                newMap.set(msg.payload.id, msg.payload.muted);
                return newMap;
              });
            }
            break;
          case 'mute':
            console.log('Received Mute Status:', msg.payload);
            setMutedUsers((prev) => {
              const newMap = new Map(prev);
              newMap.set(msg.payload.id, msg.payload.muted);
              return newMap;
            });
            break;
          case 'offer':
            console.log('Received Offer from server (renegotiation)', msg.payload);
            if (pcRef.current) {
              await pcRef.current.setRemoteDescription(new RTCSessionDescription(msg.payload));
              const answer = await pcRef.current.createAnswer();
              await pcRef.current.setLocalDescription(answer);

              ws.send(JSON.stringify({
                type: 'answer',
                roomId: roomId,
                payload: answer
              }));
            }
            break;
          case 'answer':
            console.log('Received Answer from server');
            await pcRef.current?.setRemoteDescription(new RTCSessionDescription(msg.payload));
            break;
          case 'candidate':
            await pcRef.current?.addIceCandidate(new RTCIceCandidate(msg.payload));
            break;
          case 'leave':
            console.log('User left:', msg.payload);
            setRemoteStreams((prev) => {
              const newMap = new Map(prev);
              newMap.delete(msg.payload);
              return newMap;
            });
            setUserNames((prev) => {
              const newMap = new Map(prev);
              newMap.delete(msg.payload);
              return newMap;
            });
            setMutedUsers((prev) => {
              const newMap = new Map(prev);
              newMap.delete(msg.payload);
              return newMap;
            });
            break;
        }
      } catch (err) {
        console.error('Error handling websocket message:', err);
      }
    };

    // 2. 初始化 WebRTC PeerConnection
    const stunServer = import.meta.env.VITE_STUN_SERVER || 'stun:stun.l.google.com:19302';
    const pc = new RTCPeerConnection({
      iceServers: [{ urls: stunServer }]
    });
    pcRef.current = pc;

    pc.ontrack = (event) => {
      console.log('Received remote track:', event.streams[0].id);
      const stream = event.streams[0];
      setRemoteStreams((prev) => {
        const newMap = new Map(prev);
        newMap.set(stream.id, stream);
        return newMap;
      });
    };

    pc.onicecandidate = (event) => {
      if (event.candidate) {
        ws.send(JSON.stringify({
          type: 'candidate',
          roomId: roomId,
          payload: event.candidate
        }));
      }
    };

    pc.onnegotiationneeded = async () => {
      try {
        console.log('Negotiation needed on client');
        const offer = await pc.createOffer();
        await pc.setLocalDescription(offer);
        ws.send(JSON.stringify({
          type: 'offer',
          roomId: roomId,
          payload: offer
        }));
      } catch (err) {
        console.error('Negotiation error:', err);
      }
    };

    async function setupMedia() {
        try {
          const stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: false });
          localStreamRef.current = stream;
          setLocalStream(stream);
          stream.getTracks().forEach((track) => {
            pc.addTrack(track, stream);
          });
        } catch (err) {
          console.error('Failed to get media devices:', err);
        }
    }
    setupMedia();

    return () => {
      ws.close();
      pc.close();
      localStreamRef.current?.getTracks().forEach(track => track.stop());
      setLocalStream(null);
      setWsStatus('idle');
    };
  }, [roomId, username]);

  const toggleMic = () => {
    if (localStreamRef.current) {
      const audioTrack = localStreamRef.current.getAudioTracks()[0];
      if (audioTrack) {
        audioTrack.enabled = !audioTrack.enabled;
        setIsMicOn(audioTrack.enabled);

        // Notify others about the mute status
        if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
          wsRef.current.send(JSON.stringify({
            type: 'mute',
            roomId: roomId,
            payload: { muted: !audioTrack.enabled }
          }));
        }
      }
    }
  };

  const toggleSound = () => {
    setIsSoundOn((prev) => !prev);
  };

  return { localStream, remoteStreams, userNames, mutedUsers, isMicOn, isSoundOn, toggleMic, toggleSound, wsStatus };
};
