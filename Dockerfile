# Build stage
FROM golang:1.25 AS builder

# Install ca-certificates for SSL support
RUN apt update -y && apt install -y ca-certificates

# Create app directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -o tuntun cmd/main.go

# Final stage - scratch image with SSL certificates
FROM scratch

# Copy SSL certificates from builder stage
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy the binary
COPY --from=builder /app/tuntun /tuntun

# Run the binary
ENTRYPOINT ["/tuntun"]