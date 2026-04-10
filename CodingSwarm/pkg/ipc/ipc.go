package ipc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// IPCManager handles inter-process communication
type IPCManager struct {
	upgrader    websocket.Upgrader
	clients     map[string]*websocket.Conn
	clientsMu   sync.RWMutex
	broadcastCh chan BroadcastMessage
}

// BroadcastMessage represents a message to broadcast
type BroadcastMessage struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

// TaskUpdate represents a task update message
type TaskUpdate struct {
	TaskID      string  `json:"task_id"`
	Status      string  `json:"status"`
	AgentID     string  `json:"agent_id,omitempty"`
	Output      string  `json:"output,omitempty"`
	Error       string  `json:"error,omitempty"`
	Timestamp   int64   `json:"timestamp"`
	RAMUsageMB  float64 `json:"ram_mb,omitempty"`
	TempC       float64 `json:"temp_c,omitempty"`
	StasisEvent string  `json:"stasis_event,omitempty"` // "engaged" or "resumed"
}

// NewIPCManager creates a new IPC manager
func NewIPCManager() *IPCManager {
	return &IPCManager{
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // Allow all origins for local development
			},
		},
		clients:     make(map[string]*websocket.Conn),
		broadcastCh: make(chan BroadcastMessage, 100),
	}
}

// HandleWebSocket upgrades HTTP connection to WebSocket
func (m *IPCManager) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := m.upgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "Failed to upgrade connection", http.StatusInternalServerError)
		return
	}

	clientID := fmt.Sprintf("client-%d", time.Now().UnixNano())
	
	m.clientsMu.Lock()
	m.clients[clientID] = conn
	m.clientsMu.Unlock()

	// Start read pump
	go m.readPump(clientID, conn)
	
	// Start write pump
	go m.writePump(clientID, conn)
}

// readPump reads messages from client
func (m *IPCManager) readPump(clientID string, conn *websocket.Conn) {
	defer func() {
		m.clientsMu.Lock()
		delete(m.clients, clientID)
		m.clientsMu.Unlock()
		conn.Close()
	}()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			break
		}

		// Process incoming message
		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		// Handle message based on type
		msgType, ok := msg["type"].(string)
		if !ok {
			continue
		}

		switch msgType {
		case "submit_task":
			// Forward to task router
		case "cancel_task":
			// Handle cancellation
		case "ping":
			// Respond with pong
			conn.WriteJSON(map[string]string{"type": "pong"})
		}
	}
}

// writePump writes messages to client
func (m *IPCManager) writePump(clientID string, conn *websocket.Conn) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case msg := <-m.broadcastCh:
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		case <-ticker.C:
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Broadcast sends a message to all connected clients
func (m *IPCManager) Broadcast(msgType string, payload interface{}) {
	m.broadcastCh <- BroadcastMessage{
		Type:    msgType,
		Payload: payload,
	}
}

// SendToClient sends a message to a specific client
func (m *IPCManager) SendToClient(clientID string, msgType string, payload interface{}) error {
	m.clientsMu.RLock()
	conn, exists := m.clients[clientID]
	m.clientsMu.RUnlock()

	if !exists {
		return fmt.Errorf("client not found: %s", clientID)
	}

	return conn.WriteJSON(BroadcastMessage{
		Type:    msgType,
		Payload: payload,
	})
}

// GetClientCount returns the number of connected clients
func (m *IPCManager) GetClientCount() int {
	m.clientsMu.RLock()
	defer m.clientsMu.RUnlock()
	return len(m.clients)
}

// Close closes all client connections
func (m *IPCManager) Close() {
	m.clientsMu.Lock()
	defer m.clientsMu.Unlock()

	for _, conn := range m.clients {
		conn.Close()
	}
}
