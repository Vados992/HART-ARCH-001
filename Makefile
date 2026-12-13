.PHONY: run test build up down
run:
	go run ./cmd/hart-api
test:
	go test ./...
build:
	go build ./cmd/hart-api
up:
	docker compose up --build
down:
	docker compose down
