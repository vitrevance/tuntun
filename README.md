"# TunTun - Secure Tunneling Application

TunTun is a secure client-server application that implements encrypted communication using ECDH key exchange and AES-GCM encryption.

## Features

- Secure ECDH (X25519) key exchange
- AES-GCM encryption for data transmission
- Client-server architecture
- Protocol-based message exchange
- Configurable settings via YAML files
- Interactive client with encrypted messaging
- Graceful shutdown handling

## Project Structure

```
.
├── cmd/
│   ├── main.go         # Main application entry point
│   └── test_client.go  # Simple test client
├── configs/
│   ├── client.yaml     # Client configuration
│   └── server.yaml     # Server configuration
├── internal/
│   ├── config/         # Configuration handling
│   ├── crypto/         # Encryption/decryption utilities
│   ├── keyexchange/    # ECDH key exchange implementation
│   ├── network/        # Client and server networking
│   └── protocol/       # Message protocol definitions
```

## Getting Started

### Running the Server

```bash
go run cmd/main.go -mode server -port 8080
```

Or with a configuration file:

```bash
go run cmd/main.go -mode server -config configs/server.yaml
```

### Running the Client

```bash
go run cmd/main.go -mode client -server localhost:8080
```

Or with a configuration file:

```bash
go run cmd/main.go -mode client -config configs/client.yaml
```

### Running the Test Client

```bash
go run cmd/test_client.go
```

## Configuration

### Server Configuration (configs/server.yaml)

```yaml
listen_address: ":8080"
socks5_address: ":1080"
allowed_clients:
  - "client1"
  - "client2"
private_key_data: "configs/server.key"
```

### Client Configuration (configs/client.yaml)

```yaml
server_address: "localhost:8080"
server_public_key_data: "8520f0098930a754a12a1d09b7d0b3a2c8c9f0d5e6a7b8c9d0e1f2a3b4c5d6e7"
```

## Protocol

The application uses a custom protocol with the following message types:

1. **ServerHello** - Server sends its identity public key
2. **ClientHello** - Client sends its identity public key
3. **ServerKeyExchange** - Server sends its ephemeral public key
4. **ClientKeyExchange** - Client sends its ephemeral public key
5. **EncryptedData** - Encrypted application data
6. **Heartbeat** - Keep-alive messages
7. **Disconnect** - Connection termination notification

## Security

- ECDH X25519 for key exchange
- AES-256-GCM for data encryption
- Unique ephemeral keys for each session
- Secure random nonce generation

## Development

### Running Tests

```bash
go test ./...
```

### Building

```bash
go build -o tuntun cmd/main.go
```

## Current Implementation Status

✅ **Phase 1: Core Infrastructure**
- Basic TCP server implementation
- Simple client that can connect to server
- Basic message passing between client and server
- Command-line argument parsing

✅ **Phase 2: Key Exchange Implementation**
- Implemented ECDH X25519 key exchange
- Server authentication via public key
- Session key generation and agreement
- Protection against MITM attacks

✅ **Phase 3: Encryption Implementation**
- Implemented AES-256-GCM encryption for tunnel traffic
- Integrated with ECDH-generated session keys
- Encrypt/decrypt functions for data transmission

🔄 **Phase 4: Tunnel Functionality** (In Progress)
- Traffic capture and forwarding
- Basic packet encapsulation
- Connection management
- Tunnel protocol implementation

## Future Enhancements

- SOCKS5 proxy implementation
- Mutual authentication
- Session resumption
- Perfect forward secrecy enforcement
- Connection pooling
- Rate limiting
- Logging framework
- Web-based management interface
- HTTP CONNECT tunneling
- UDP support
"