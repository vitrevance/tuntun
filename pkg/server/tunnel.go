package server

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// TunnelServer represents a WebSocket tunnel server
type TunnelServer struct {
	addr             string
	upgrader         websocket.Upgrader
	clients          map[string]*TunnelClient
	authorizedTokens map[string]bool
	clientsMux       sync.RWMutex
	conns            map[uint64]*Conn
	connsMux         sync.Mutex
}

// TunnelClient represents a connected client
type TunnelClient struct {
	conn   *WebsocketConn
	token  string
	userID string
}

// NewTunnelServer creates a new tunnel server instance
func NewTunnelServer(addr string, authorizedTokens []string) *TunnelServer {
	// Convert the slice of authorized tokens to a map for efficient lookup
	tokenMap := make(map[string]bool)
	for _, token := range authorizedTokens {
		tokenMap[token] = true
	}

	return &TunnelServer{
		addr: addr,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				// Allow connections from any origin
				return true
			},
		},
		clients:          make(map[string]*TunnelClient),
		authorizedTokens: tokenMap,
		conns:            make(map[uint64]*Conn),
	}
}

// Start begins listening for WebSocket connections
func (s *TunnelServer) Start() error {
	// Register the WebSocket endpoint
	http.HandleFunc("/tunnel", s.handleWebSocket)

	// Start the HTTP server
	fmt.Printf("Tunnel server starting on %s\n", s.addr)
	return http.ListenAndServe(s.addr, nil)
}

// handleWebSocket handles incoming WebSocket connections
func (s *TunnelServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Check for authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		log.Println("Missing Authorization header")
		http.Error(w, "Missing Authorization header", http.StatusUnauthorized)
		return
	}

	// Extract bearer token
	tokenParts := strings.Split(authHeader, " ")
	if len(tokenParts) != 2 || strings.ToLower(tokenParts[0]) != "bearer" {
		log.Println("Invalid Authorization header format")
		http.Error(w, "Invalid Authorization header", http.StatusUnauthorized)
		return
	}

	token := tokenParts[1]

	// Validate token against authorized tokens list
	userID, err := s.validateToken(token)
	if err != nil {
		log.Printf("Invalid token: %v\n", err)
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// Upgrade the connection to a WebSocket
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v\n", err)
		return
	}

	// Create a new client
	client := &TunnelClient{
		conn:   &WebsocketConn{conn: conn},
		token:  token,
		userID: userID,
	}

	// Add client to the server
	clientID := s.addClient(client)
	log.Printf("Client %s connected (UserID: %s)\n", clientID, userID)

	// Handle messages from this client
	s.handleClientMessages(clientID, client)
}

// validateToken validates the bearer token against the authorized tokens list and returns the user ID
func (s *TunnelServer) validateToken(token string) (string, error) {
	// Check if the token is in our authorized tokens list
	if !s.authorizedTokens[token] {
		return "", fmt.Errorf("token not authorized")
	}

	// Simple validation - in reality, you'd decode a JWT or check a database
	// We'll just return a mock user ID
	return "user_" + token[len(token)-8:], nil // Mock user ID based on last 8 chars of token
}

// addClient adds a client to the server's client list
func (s *TunnelServer) addClient(client *TunnelClient) string {
	s.clientsMux.Lock()
	defer s.clientsMux.Unlock()

	// Generate a simple client ID
	clientID := fmt.Sprintf("client_%d", time.Now().UnixNano())
	s.clients[clientID] = client
	return clientID
}

// removeClient removes a client from the server's client list
func (s *TunnelServer) removeClient(clientID string) {
	s.clientsMux.Lock()
	defer s.clientsMux.Unlock()

	delete(s.clients, clientID)
}

// handleClientMessages handles messages from a connected client
func (s *TunnelServer) handleClientMessages(clientID string, client *TunnelClient) {
	defer func() {
		client.conn.Close()
		s.removeClient(clientID)
		log.Printf("Client %s disconnected\n", clientID)
	}()

	for {
		// Read message from client
		messageType, message, err := client.conn.ReadMessage()
		if err != nil {
			log.Printf("Error reading message from client %s: %v\n", clientID, err)
			return
		}

		log.Printf("Received message from client %s %d bytes\n", clientID, len(message))

		// Process the message based on its type
		switch messageType {
		case websocket.TextMessage:
			// Echo the message back for now (placeholder for actual tunneling logic)
			err = client.conn.WriteMessage(websocket.TextMessage, []byte("Echo: "+string(message)))
			if err != nil {
				log.Printf("Error sending message to client %s: %v\n", clientID, err)
				return
			}
		case websocket.BinaryMessage:
			if len(message) < 8 {
				log.Printf("Binary message too short from client %s\n", clientID)
				continue
			}

			// Parse the connection ID from the first 8 bytes
			connID := binary.LittleEndian.Uint64(message[:8])

			// Find the corresponding connection
			s.connsMux.Lock()
			conn, exists := s.conns[connID]
			s.connsMux.Unlock()

			if !exists {
				log.Printf("Connection %d not found for client %s\n", connID, clientID)
				continue
			}

			if len(message) < 9 {
				close(conn.buf)
				conn.Close()
			} else {
				// Put the message data (without the connection ID) into the connection's buffer
				select {
				case conn.buf <- message[8:]:
				default:
					log.Printf("Connection %d buffer full, dropping message\n", connID)
				}
			}
		}
	}
}

// generateConnectionID generates a random uint64 connection ID
func (s *TunnelServer) generateConnectionID() (uint64, error) {
	// Generate random bytes
	b := make([]byte, 8)
	_, err := rand.Read(b)
	if err != nil {
		return 0, err
	}

	// Convert bytes to uint64
	id := binary.LittleEndian.Uint64(b)
	return id, nil
}

// Connect sends a connect message to a specific client
func (s *TunnelServer) ConnectTo(endpoint string, client string) (*Conn, error) {
	s.clientsMux.RLock()
	defer s.clientsMux.RUnlock()

	c := s.clients[client]
	if c == nil {
		return nil, fmt.Errorf("client not found")
	}

	// generate random uint64 connection id
	connID, err := s.generateConnectionID()
	if err != nil {
		log.Printf("Error generating connection ID: %v\n", err)
		return nil, err
	}

	err = c.conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("CONNECT %d %s", connID, endpoint)))
	if err != nil {
		log.Printf("Error sending to client %s: %v\n", client, err)
		return nil, err
	}

	conn := &Conn{
		ID:      connID,
		buf:     make(chan []byte, 512),
		partbuf: nil,
		c:       c.conn,
		s:       s,
	}

	s.connsMux.Lock()
	s.conns[connID] = conn
	defer s.connsMux.Unlock()

	return conn, nil
}

// Connect sends a connect message to a specific client
func (s *TunnelServer) Connect(endpoint string) (*Conn, error) {
	s.clientsMux.RLock()
	var c string
	for k, _ := range s.clients {
		c = k
		break
	}
	s.clientsMux.RUnlock()
	return s.ConnectTo(endpoint, c)
}

type Conn struct {
	ID          uint64
	buf         chan []byte
	partbuf     []byte
	c           *WebsocketConn
	s           *TunnelServer
	writeClosed bool
}

func (t *Conn) Write(data []byte) (int, error) {
	messageBuf := make([]byte, 8+len(data))
	binary.LittleEndian.PutUint64(messageBuf, t.ID)
	copy(messageBuf[8:], data)
	if err := t.c.WriteMessage(websocket.BinaryMessage, messageBuf); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (t *Conn) Read(buf []byte) (int, error) {
	chunk := t.partbuf
	if chunk == nil {
		ok := false
		chunk, ok = <-t.buf
		if !ok {
			return 0, io.EOF
		}
	}
	if len(chunk) <= len(buf) {
		return copy(buf, chunk), nil
	}
	n := copy(buf, chunk)
	t.partbuf = chunk[n:]
	return n, nil
}

func (t *Conn) Close() error {
	t.s.connsMux.Lock()
	defer t.s.connsMux.Unlock()
	delete(t.s.conns, t.ID)
	return nil
}
