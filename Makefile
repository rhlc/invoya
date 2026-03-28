.PHONY: build run test clean docker-up docker-down migrate-up migrate-down

# Build the Go binary
build:
	go build -o invoya ./cmd/invoya

# Run locally (requires .env and local Postgres)
run:
	go run ./cmd/invoya

# Run tests
test:
	go test ./... -v -count=1

# Clean build artifacts
clean:
	rm -f invoya

# Docker
docker-up:
	docker compose up --build -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f app

# Database migrations (requires golang-migrate CLI)
migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

# Format and lint
fmt:
	go fmt ./...
	go vet ./...
