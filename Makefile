.PHONY: run build tidy migrate-up

run:
	go run ./cmd/api

build:
	go build -o bin/kasir-api ./cmd/api

tidy:
	go mod tidy

migrate-up:
	for f in migrations/*.up.sql; do psql -d kasir_pos -v ON_ERROR_STOP=1 -f "$$f"; done
