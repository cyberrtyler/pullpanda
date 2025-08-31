.PHONY: build run clean test deps

# Build the application
build:
	go build -o bin/pullpanda ./cmd/server

# Run the application
run: build
	./bin/pullpanda

# Run without building (for development)
dev:
	go run ./cmd/server

# Download dependencies
deps:
	go mod download
	go mod tidy

# Clean build artifacts
clean:
	rm -rf bin/

# Run tests
test:
	go test ./...

# Build for production with optimizations
build-prod:
	CGO_ENABLED=1 go build -ldflags="-w -s" -o bin/pullpanda ./cmd/server

# Install dependencies and build
install: deps build

# Default target
all: deps build