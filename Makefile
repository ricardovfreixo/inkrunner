.PHONY: build run dev css css-watch clean test install-deps help

# Build the application binary
build: css
	@echo "Building inkrunner..."
	go build -o bin/inkrunner ./cmd/server

# Run the application (builds first)
run: build
	@echo "Starting inkrunner..."
	./bin/inkrunner

# Run with hot reload (Go + CSS watching)
dev:
	@npm run build:css
	@command -v air >/dev/null 2>&1 || (echo "air not installed. Install with: go install github.com/air-verse/air@latest"; exit 1)
	@echo "Starting dev server with hot reload..."
	@trap 'kill 0' EXIT; npm run watch:css & air

# Build TailwindCSS
css:
	@echo "Building CSS..."
	npm run build:css

# Watch TailwindCSS for changes
css-watch:
	@echo "Watching CSS..."
	npm run watch:css

# Clean build artifacts and databases
clean:
	@echo "Cleaning build artifacts..."
	rm -rf bin/
	rm -f *.db
	@echo "Clean complete"

# Run all tests
test:
	@echo "Running tests..."
	go test ./...

# Install npm dependencies
install-deps:
	npm install

# Show help
help:
	@echo "Available targets:"
	@echo "  make build        - Build the application binary"
	@echo "  make run          - Build and run the application"
	@echo "  make dev          - Run with hot reload (using air if available)"
	@echo "  make css          - Build TailwindCSS"
	@echo "  make css-watch    - Watch CSS files for changes"
	@echo "  make clean        - Remove build artifacts and databases"
	@echo "  make test         - Run all tests"
	@echo "  make install-deps - Install npm dependencies"
	@echo "  make help         - Show this help message"
