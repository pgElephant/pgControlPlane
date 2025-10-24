package websocket

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rs/zerolog/log"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins in development
	},
}

// Manager manages WebSocket connections
type Manager struct {
	clients    map[*Client]bool
	register   chan *Client
	unregister chan *Client
	broadcast  chan *Message
	mu         sync.RWMutex
}

// Client represents a WebSocket client
type Client struct {
	conn          *websocket.Conn
	send          chan *Message
	subscriptions map[string]bool
	mu            sync.RWMutex
}

// Message represents a WebSocket message
type Message struct {
	Type      string                 `json:"type"`
	ClusterID string                 `json:"cluster_id,omitempty"`
	NodeID    string                 `json:"node_id,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Data      map[string]interface{} `json:"data"`
}

// NewManager creates a new WebSocket manager
func NewManager() *Manager {
	mgr := &Manager{
		clients:    make(map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan *Message, 256),
	}

	go mgr.run()

	return mgr
}

// run runs the manager's event loop
func (m *Manager) run() {
	for {
		select {
		case client := <-m.register:
			m.mu.Lock()
			m.clients[client] = true
			m.mu.Unlock()
			log.Info().Msg("client registered")

		case client := <-m.unregister:
			m.mu.Lock()
			if _, ok := m.clients[client]; ok {
				delete(m.clients, client)
				close(client.send)
			}
			m.mu.Unlock()
			log.Info().Msg("client unregistered")

		case message := <-m.broadcast:
			m.mu.RLock()
			for client := range m.clients {
				// Check if client is subscribed to this message
				if message.ClusterID != "" {
					client.mu.RLock()
					subscribed := client.subscriptions[message.ClusterID]
					client.mu.RUnlock()

					if !subscribed {
						continue
					}
				}

				select {
				case client.send <- message:
				default:
					// Client's send channel is full, close it
					close(client.send)
					delete(m.clients, client)
				}
			}
			m.mu.RUnlock()
		}
	}
}

// HandleConnection handles a new WebSocket connection
func (m *Manager) HandleConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Error().Err(err).Msg("failed to upgrade connection")
		return
	}

	client := &Client{
		conn:          conn,
		send:          make(chan *Message, 256),
		subscriptions: make(map[string]bool),
	}

	m.register <- client

	// Start goroutines for reading and writing
	go client.writePump()
	go client.readPump(m)
}

// Broadcast broadcasts a message to all connected clients
func (m *Manager) Broadcast(msg *Message) {
	msg.Timestamp = time.Now()
	m.broadcast <- msg
}

// BroadcastClusterEvent broadcasts a cluster-specific event
func (m *Manager) BroadcastClusterEvent(clusterID, eventType string, data map[string]interface{}) {
	m.Broadcast(&Message{
		Type:      eventType,
		ClusterID: clusterID,
		Data:      data,
	})
}

// readPump pumps messages from the WebSocket connection to the manager
func (c *Client) readPump(m *Manager) {
	defer func() {
		m.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Error().Err(err).Msg("unexpected close error")
			}
			break
		}

		// Parse message
		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Error().Err(err).Msg("failed to parse message")
			continue
		}

		// Handle subscription requests
		if action, ok := msg["action"].(string); ok {
			if action == "subscribe" {
				if clusterID, ok := msg["cluster_id"].(string); ok {
					c.mu.Lock()
					c.subscriptions[clusterID] = true
					c.mu.Unlock()
					log.Info().Str("cluster_id", clusterID).Msg("client subscribed to cluster")
				}
			} else if action == "unsubscribe" {
				if clusterID, ok := msg["cluster_id"].(string); ok {
					c.mu.Lock()
					delete(c.subscriptions, clusterID)
					c.mu.Unlock()
					log.Info().Str("cluster_id", clusterID).Msg("client unsubscribed from cluster")
				}
			}
		}
	}
}

// writePump pumps messages from the manager to the WebSocket connection
func (c *Client) writePump() {
	ticker := time.NewTicker(54 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				// Manager closed the channel
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteJSON(message); err != nil {
				log.Error().Err(err).Msg("failed to write message")
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
