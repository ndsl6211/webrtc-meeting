# WebRTC SFU Meeting App (Golang + React)

This is a lightweight real-time voice meeting system prototype. it demonstrates how to implement an SFU (Selective Forwarding Unit) backend using **Golang (Pion)** and a modern frontend using **React**.

## Key Features

- **SFU Architecture**: Each participant uploads their media stream only once; the server forwards it to all other participants, saving upload bandwidth.
- **Signaling**: WebSocket-based exchange of SDP (Session Description Protocol) and ICE Candidates.
- **Graceful Shutdown**: Handles system signals (SIGINT/SIGTERM) to safely disconnect all clients and clear resources.
- **Config Management**: Environment variable support using `Viper` (Go) and `import.meta.env` (Vite).

## Project Structure

```text
.
├── cmd/server/main.go      # Go backend entry point
├── internal/
│   ├── signaling/          # WebSocket signaling & room management
│   └── sfu/                # WebRTC peer management & RTP forwarding
├── client/                 # React frontend (Vite + TS)
├── .env.example            # Backend environment example
└── .gitignore              # Git ignore rules
```

## Prerequisites

- **Go**: v1.25 or higher
- **Node.js**: v18 or higher (for the frontend)

## Quick Start

### 1. Backend (Go)
1. Create a `.env` file: `cp .env.example .env`
2. Start the server:

   ```bash
   go run cmd/server/main.go
   ```

   *The server listens on `http://localhost:8000` by default.*

### 2. Frontend (React)
1. Navigate to the client directory and install dependencies:

   ```bash
   cd client
   npm install
   ```
2. Create a `.env` file: `cp .env.example .env`
3. Start the development server:

   ```bash
   npm run dev
   ```

   *Open `http://localhost:5173` to start testing.*
