# Tuntun - TCP Tunnel over WebSocket

Tuntun is a lightweight TCP tunneling solution that allows you to securely route TCP traffic over WebSocket connections. It consists of a server and client component that work together to establish tunnels for various networking applications.

## Architecture

```
┌─────────────┐       ┌───────────────┐
│   Client    │──────►│ Tuntun Server │
│ Applications│       │ (SOCKS5/HTTP) │
└─────────────┘       └───────────────┘
                              │
                              ▼
┌─────────────┐       ┌──────────────┐
│ Destination │◄──────│ Tuntun Client│
│   Services  │       │              │
└─────────────┘       └──────────────┘
```

## How It Works

1. **Server Setup**: The Tuntun server listens for WebSocket connections from authenticated clients
2. **Client Connection**: Clients connect to the server using a bearer token for authentication
3. **Proxy Integration**: The server can run an HTTP/SOCKS5 proxy to transfer traffic
4. **Tunnel Creation**: When a proxy receives a connection request, it creates a tunnel through the WebSocket to the client
5. **Data Transfer**: TCP data is encapsulated and transferred bidirectionally over the WebSocket connection

## Installation

### Prerequisites

- Go 1.24 or higher
- Git

### Building from Source

```bash
# Clone the repository
git clone https://github.com/yourusername/tuntun.git
cd tuntun

# Build the application
go build -o tuntun cmd/main.go

# Or install directly
go install cmd/main.go
```

## Usage

### Running the Server

```bash
# Start server with WS at 8080 and SOCKS5/HTTP proxy at 1080
./tuntun -m server -t YOUR_SECRET_TOKEN -a :8080 -p :1080
```

### Running the Client

```bash
# Connect to server
./tuntun -m client -t YOUR_SECRET_TOKEN -a ws://server-address:8080/tunnel
```

### Environment Variables

All command-line flags can also be set using environment variables:

| Flag | Environment Variable | Description |
|------|---------------------|-------------|
| `-m` | `MODE` | Operation mode (`server` or `client`) |
| `-t` | `TOKEN` | Authentication token |
| `-a` | `ADDRESS` | Listen address (server) or server address (client) |
| `-p` | `PROXY_ADDR` | Proxy listen address (server only) |

### Using the Proxy

When running the server with proxy enabled (`-p` flag), you can configure your applications to use:

- **HTTP Proxy**: `http://server-ip:proxy-port`
- **SOCKS5 Proxy**: `socks5://server-ip:proxy-port`

## Security Considerations

- Always use strong, unique tokens for authentication
- Consider running the server behind TLS termination (nginx, etc.)
- Restrict access to the server using firewall rules
- Regularly rotate authentication tokens

## Use Cases

- **Bypassing Firewalls**: Access internal services from outside a restrictive network
- **Secure Remote Access**: Provide secure access to development environments
- **Service Exposure**: Expose local services to the internet securely
- **Traffic Inspection**: Intercept and inspect HTTP/SOCKS traffic for analysis
