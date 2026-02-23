package server

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// ProxyServer represents a combined HTTP/SOCKS5 proxy server
type ProxyServer struct {
	listener net.Listener
	addr     string
	tunnel   *TunnelServer
}

// NewProxyServer creates a new proxy server instance
func NewProxyServer(addr string, tun *TunnelServer) *ProxyServer {
	return &ProxyServer{
		addr:   addr,
		tunnel: tun,
	}
}

// Start starts the combined proxy server
func (p *ProxyServer) Start() error {
	var err error
	p.listener, err = net.Listen("tcp", p.addr)
	if err != nil {
		return fmt.Errorf("failed to start listener: %w", err)
	}

	fmt.Printf("Combined Proxy Server started on %s\n", p.addr)

	// Accept connections in a loop
	go func() {
		for {
			conn, err := p.listener.Accept()
			if err != nil {
				// Check if server was closed
				select {
				case <-time.After(time.Millisecond):
					fmt.Printf("Error accepting connection: %v\n", err)
				default:
					return
				}
				continue
			}

			// Handle each connection in a separate goroutine
			go p.handleConnection(conn)
		}
	}()

	return nil
}

// handleConnection detects the protocol and routes accordingly
func (p *ProxyServer) handleConnection(conn net.Conn) {
	defer conn.Close()

	pconn := &protoConn{
		Conn:   conn,
		reader: bufio.NewReader(conn),
	}

	// Peek at the first byte to determine protocol
	b, err := pconn.Peek(1)
	if err != nil {
		fmt.Printf("Error peeking at connection: %v\n", err)
		return
	}

	// Determine protocol based on first byte
	switch b[0] {
	case 0x05: // SOCKS5
		p.handleSocks5(pconn)
	default: // Assume HTTP
		p.handleHttp(conn, pconn.reader)
	}
}

// handleHttp handles HTTP protocol connections

// handleSocks5 handles SOCKS5 protocol connections
func (p *ProxyServer) handleHttp(clientConn net.Conn, reader *bufio.Reader) {
	host, port, err := parseConnectRequest(reader)
	if err != nil {
		fmt.Printf("Failed to parse CONNECT request: %v\n", err)
		return
	}

	fmt.Printf("Received CONNECT request for %s:%d\n", host, port)
	p.handleHTTPSProxySimple(clientConn, host, port)
}

func (p *ProxyServer) handleSocks5(clientConn net.Conn) {
	// Read SOCKS5 greeting
	version, err := readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading SOCKS5 version: %v\n", err)
		return
	}

	if version != 0x05 {
		fmt.Printf("Unsupported SOCKS version: %d\n", version)
		return
	}

	// Read number of authentication methods
	nmethods, err := readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading nmethods: %v\n", err)
		return
	}

	// Read authentication methods
	methods := make([]byte, nmethods)
	_, err = io.ReadFull(clientConn, methods)
	if err != nil {
		fmt.Printf("Error reading methods: %v\n", err)
		return
	}

	// For now, we only support no authentication (0x00)
	noAuthSupported := false
	for _, method := range methods {
		if method == 0x00 {
			noAuthSupported = true
			break
		}
	}

	// Select authentication method
	var selectedMethod byte
	if noAuthSupported {
		selectedMethod = 0x00 // No authentication
	} else {
		selectedMethod = 0xFF // No acceptable methods
	}

	// Send selected authentication method
	_, err = clientConn.Write([]byte{0x05, selectedMethod})
	if err != nil {
		fmt.Printf("Error sending method selection: %v\n", err)
		return
	}

	// If no acceptable methods, close connection
	if selectedMethod == 0xFF {
		fmt.Println("No acceptable authentication methods")
		return
	}

	// Read connection request
	version, err = readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading request version: %v\n", err)
		return
	}

	if version != 0x05 {
		fmt.Printf("Unsupported SOCKS version in request: %d\n", version)
		return
	}

	cmd, err := readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading command: %v\n", err)
		return
	}

	// Only support CONNECT command (0x01)
	if cmd != 0x01 {
		fmt.Printf("Unsupported SOCKS command: %d\n", cmd)
		// Send error response
		clientConn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
		return
	}

	// Skip RSV field
	_, err = readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading RSV: %v\n", err)
		return
	}

	// Read address type
	atyp, err := readByte(clientConn)
	if err != nil {
		fmt.Printf("Error reading address type: %v\n", err)
		return
	}

	// Parse destination address based on address type
	var host string
	switch atyp {
	case 0x01: // IPv4
		ip := make([]byte, 4)
		_, err = io.ReadFull(clientConn, ip)
		if err != nil {
			fmt.Printf("Error reading IPv4 address: %v\n", err)
			return
		}
		host = net.IP(ip).String()
	case 0x03: // Domain name
		addrLen, err := readByte(clientConn)
		if err != nil {
			fmt.Printf("Error reading domain length: %v\n", err)
			return
		}
		domain := make([]byte, addrLen)
		_, err = io.ReadFull(clientConn, domain)
		if err != nil {
			fmt.Printf("Error reading domain: %v\n", err)
			return
		}
		host = string(domain)
	case 0x04: // IPv6
		ip := make([]byte, 16)
		_, err = io.ReadFull(clientConn, ip)
		if err != nil {
			fmt.Printf("Error reading IPv6 address: %v\n", err)
			return
		}
		host = net.IP(ip).String()
	default:
		fmt.Printf("Unsupported address type: %d\n", atyp)
		// Send error response
		clientConn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
		return
	}

	// Read port
	portBytes := make([]byte, 2)
	_, err = io.ReadFull(clientConn, portBytes)
	if err != nil {
		fmt.Printf("Error reading port: %v\n", err)
		return
	}
	port := int(portBytes[0])<<8 | int(portBytes[1])

	// Format host:port
	target := net.JoinHostPort(host, strconv.Itoa(port))
	fmt.Printf("SOCKS5 CONNECT request to: %s\n", target)

	// Connect through tunnel
	tun, err := p.tunnel.Connect(target)
	if err != nil {
		fmt.Printf("Failed to connect to target: %v\n", err)
		// Send error response
		clientConn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
		return
	}
	defer tun.Close()

	// Send success response
	// Reply with dummy IP since we're tunneling through WebSocket
	successReply := []byte{0x05, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	_, err = clientConn.Write(successReply)
	if err != nil {
		fmt.Printf("Error sending success reply: %v\n", err)
		return
	}

	// Tunnel data between client and target
	go func() {
		defer tun.Close()
		io.Copy(tun, clientConn)
	}()

	io.Copy(clientConn, tun)
}

// Stop gracefully stops the proxy server
func (p *ProxyServer) Stop() error {
	fmt.Println("Stopping proxy server...")
	if p.listener != nil {
		return p.listener.Close()
	}
	return nil
}

func parseConnectRequest(reader *bufio.Reader) (string, int, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", 0, err
	}

	parts := strings.Split(line, " ")
	if len(parts) < 3 || parts[0] != "CONNECT" || !strings.HasPrefix(parts[2], "HTTP/1.") {
		return "", 0, errors.New("invalid CONNECT request")
	}

	hostPort := strings.Split(parts[1], ":")
	if len(hostPort) != 2 {
		return "", 0, errors.New("invalid host:port format")
	}

	port, err := strconv.Atoi(hostPort[1])
	if err != nil {
		return "", 0, err
	}

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", 0, err
		}
		if line == "\r\n" {
			break
		}
	}

	return hostPort[0], port, nil
}

// Helper functions

// readByte reads a single byte from the connection
func readByte(conn net.Conn) (byte, error) {
	buf := make([]byte, 1)
	_, err := conn.Read(buf)
	if err != nil {
		return 0, err
	}
	return buf[0], nil
}

func (p *ProxyServer) handleHTTPSProxySimple(clientConn net.Conn, host string, port int) {
	target := net.JoinHostPort(host, strconv.Itoa(port))
	tun, err := p.tunnel.Connect(target)
	if err != nil {
		fmt.Printf("Failed to connect to target: %v\n", err)
		clientConn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer tun.Close()

	clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	go func() {
		defer tun.Close()
		io.Copy(tun, clientConn)
	}()

	io.Copy(clientConn, tun)
}

// protoConn wraps a connection with a buffered reader
type protoConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *protoConn) Read(b []byte) (int, error) {
	return c.reader.Read(b)
}

func (c *protoConn) Peek(n int) ([]byte, error) {
	return c.reader.Peek(n)
}
