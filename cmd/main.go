package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"tuntun/pkg/client"
	"tuntun/pkg/server"
)

func main() {
	// Define command-line flags
	mode := flag.String("m", getEnvOrDefault("MODE", ""), "Mode: server or client")
	token := flag.String("t", getEnvOrDefault("TOKEN", ""), "Token for authentication")
	address := flag.String("a", getEnvOrDefault("ADDRESS", ""), "Listen address for server (:8080) or server address for client (http://127.0.0.1:8080)")
	proxyAddr := flag.String("p", getEnvOrDefault("PROXY_ADDR", ""), "Listen address for HTTP proxy (server only)")

	flag.Parse()

	// Validate required flags
	if *mode == "" {
		log.Fatal("Mode (-m) is required. Use 'server' or 'client'")
	}

	if *token == "" {
		log.Fatal("Token (-t) is required")
	}

	if *address == "" {
		log.Fatal("Address (-a) is required")
	}

	// Handle server mode
	if *mode == "server" {
		runServer(*token, *address, *proxyAddr)
	} else if *mode == "client" {
		runClient(*token, *address)
	} else {
		log.Fatalf("Invalid mode: %s. Use 'server' or 'client'", *mode)
	}
}

// getEnvOrDefault returns the environment variable value if set, otherwise returns the default value
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func runServer(token, address, proxyAddr string) {
	fmt.Println("Starting tunnel server...")

	// Create tunnel server with the provided token
	tunnelServer := server.NewTunnelServer(address, []string{token})

	// If proxy address is provided, start HTTP proxy
	if proxyAddr != "" {
		fmt.Println("Starting HTTP proxy...")
		proxyServer := server.NewProxyServer(proxyAddr, tunnelServer)
		if err := proxyServer.Start(); err != nil {
			log.Fatalf("Failed to start proxy server: %v", err)
		}
	}

	// Set up signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start tunnel server in a goroutine
	go func() {
		if err := tunnelServer.Start(); err != nil {
			log.Fatalf("Failed to start tunnel server: %v", err)
		}
	}()

	fmt.Println("Server started. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	<-sigChan
	fmt.Println("\nShutting down server...")
}

func runClient(token, serverAddr string) {
	fmt.Println("Starting tunnel client...")

	// Create tunnel client with the provided server address and token
	tunnelClient := client.NewTunnelClient(serverAddr, token)

	// Set up signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start client in a goroutine
	go func() {
		if err := tunnelClient.Start(); err != nil {
			log.Fatalf("Client error: %v", err)
		}
	}()

	fmt.Println("Client started. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	<-sigChan
	fmt.Println("\nShutting down client...")

	// Close client connection
	if err := tunnelClient.Close(); err != nil {
		log.Printf("Error closing client: %v", err)
	}
}
