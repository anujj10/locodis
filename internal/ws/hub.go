package ws

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"locodis/internal/domain"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*websocket.Conn]struct{}
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*websocket.Conn]struct{}),
	}
}

func (h *Hub) Register(roomID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[roomID]; !ok {
		h.clients[roomID] = make(map[*websocket.Conn]struct{})
	}
	h.clients[roomID][conn] = struct{}{}
}

func (h *Hub) Unregister(roomID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if roomClients, ok := h.clients[roomID]; ok {
		delete(roomClients, conn)
		if len(roomClients) == 0 {
			delete(h.clients, roomID)
		}
	}
}

func (h *Hub) Broadcast(roomID string, eventType string, payload interface{}) {
	h.mu.RLock()
	roomClients := h.clients[roomID]
	conns := make([]*websocket.Conn, 0, len(roomClients))
	for conn := range roomClients {
		conns = append(conns, conn)
	}
	h.mu.RUnlock()

	if len(conns) == 0 {
		return
	}

	msg, err := json.Marshal(domain.Event{
		Type:      eventType,
		RoomID:    roomID,
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	})
	if err != nil {
		return
	}

	for _, conn := range conns {
		_ = conn.WriteMessage(websocket.TextMessage, msg)
	}
}
