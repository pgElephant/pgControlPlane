# Build stage
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git make

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build
RUN make build

# Runtime stage
FROM alpine:latest

RUN apk add --no-cache ca-certificates postgresql-client

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/build/pgcp /usr/local/bin/pgcp

# Create non-root user
RUN addgroup -g 1000 pgcp && \
    adduser -D -u 1000 -G pgcp pgcp

USER pgcp

# Expose ports
EXPOSE 8080 9090 2112

ENTRYPOINT ["/usr/local/bin/pgcp"]

