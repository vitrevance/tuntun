package client

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// TunnelClient represents a WebSocket tunnel client
type TunnelClient struct {
	serverURL      string
	bearerToken    string
	conn           *websocket.Conn
	reconnectDelay time.Duration
	tcpConns       map[uint64]net.Conn
	tcpConnsMutex  sync.RWMutex

	connMux sync.Mutex
}

// NewTunnelClient creates a new tunnel client instance
func NewTunnelClient(serverURL, bearerToken string) *TunnelClient {
	return &TunnelClient{
		serverURL:      serverURL,
		bearerToken:    bearerToken,
		reconnectDelay: 5 * time.Second,
		tcpConns:       make(map[uint64]net.Conn),
	}
}

// connect establishes a WebSocket connection to the server
func (c *TunnelClient) connect() error {
	u, err := url.Parse(c.serverURL)
	if err != nil {
		return fmt.Errorf("invalid server URL: %w", err)
	}

	// Prepare WebSocket configuration
	header := make(http.Header)
	header.Set("Authorization", "Bearer "+c.bearerToken)

	// Establish connection
	conn, _, err := websocket.DefaultDialer.Dial(u.String(), header)
	if err != nil {
		return fmt.Errorf("failed to connect to server: %w", err)
	}

	c.conn = conn
	fmt.Println("Connected to tunnel server")
	return nil
}

// Close closes the WebSocket connection
func (c *TunnelClient) Close() error {
	c.tcpConnsMutex.Lock()
	defer c.tcpConnsMutex.Unlock()

	// Close all TCP connections
	for id, tcpConn := range c.tcpConns {
		tcpConn.Close()
		delete(c.tcpConns, id)
	}

	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		if err != nil {
			return fmt.Errorf("error closing connection: %w", err)
		}
	}
	return nil
}

// reconnect attempts to reconnect to the server
func (c *TunnelClient) reconnect() error {
	fmt.Printf("Reconnecting in %v...\n", c.reconnectDelay)
	time.Sleep(c.reconnectDelay)

	err := c.Close()
	if err != nil {
		fmt.Printf("Error closing previous connection: %v\n", err)
	}

	return c.connect()
}

// Start starts listening for messages from the WebSocket connection
func (c *TunnelClient) Start() error {
	err := c.connect()
	if err != nil {
		return err
	}
	for {
		// Read message from WebSocket
		messageType, message, err := c.conn.ReadMessage()
		if err != nil {
			fmt.Printf("Error reading message: %v\n", err)
			// Attempt to reconnect
			if err := c.reconnect(); err != nil {
				fmt.Printf("Reconnection failed: %v\n", err)
				return err
			}
			continue
		}

		// Process text messages only
		if messageType == websocket.TextMessage {
			if err := c.processConnect(string(message)); err != nil {
				fmt.Printf("Error processing connect: %v\n", err)
			}
		} else if messageType == websocket.BinaryMessage {
			id := binary.LittleEndian.Uint64(message)
			c.tcpConnsMutex.RLock()
			conn, ok := c.tcpConns[id]
			c.tcpConnsMutex.RUnlock()
			if !ok {
				// send close signal
				c.writeBinary(message[:8])
				continue
			}
			_, err := conn.Write(message[8:])
			if err != nil {
				conn.Close()
				c.writeBinary(message[:8])
			}
		}
	}
}

// processConnect handles parsing and processing of incoming text messages
func (c *TunnelClient) processConnect(message string) error {
	// Parse message according to template: "CONNECT <uint64 id> <string endpoint>"
	parts := strings.SplitN(message, " ", 3)
	if len(parts) != 3 || parts[0] != "CONNECT" {
		return fmt.Errorf("invalid message format: %s", message)
	}

	// Parse ID
	id, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid ID format: %w", err)
	}

	// Extract endpoint
	endpoint := parts[2]

	// Create TCP connection to endpoint
	tcpConn, err := net.Dial("tcp", endpoint)
	if err != nil {
		return fmt.Errorf("failed to connect to endpoint %s: %w", endpoint, err)
	}

	// Store connection in map with ID as key
	c.tcpConnsMutex.Lock()
	c.tcpConns[id] = tcpConn
	c.tcpConnsMutex.Unlock()

	fmt.Printf("Created TCP connection for ID %d to endpoint %s\n", id, endpoint)

	// Start handling data transfer between WebSocket and TCP connection
	go c.handleTCPConnection(id, tcpConn)

	return nil
}

// handleTCPConnection manages data transfer between WebSocket and TCP connection
func (c *TunnelClient) handleTCPConnection(id uint64, tcpConn net.Conn) {
	defer func() {
		// Clean up connection when done
		c.tcpConnsMutex.Lock()
		defer c.tcpConnsMutex.Unlock()
		if conn, exists := c.tcpConns[id]; exists {
			conn.Close()
			delete(c.tcpConns, id)
		}
	}()

	reader := bufio.NewReader(tcpConn)
	buffer := make([]byte, 4096)

	binary.LittleEndian.PutUint64(buffer, id)

	for {
		n, err := reader.Read(buffer[8:])
		if err != nil {
			fmt.Printf("Error reading from TCP connection for ID %d: %v\n", id, err)
			return
		}

		// Send data back through WebSocket
		if err := c.writeBinary(buffer[:n+8]); err != nil {
			fmt.Printf("Error sending data through WebSocket for ID %d: %v\n", id, err)
			return
		}
	}
}

func (c *TunnelClient) writeBinary(data []byte) error {
	c.connMux.Lock()
	defer c.connMux.Unlock()
	return c.conn.WriteMessage(websocket.BinaryMessage, data)
}
