GO ?= go
BIN_DIR := bin

.PHONY: all build test vet tidy run up down clean

all: build

build:
	$(GO) build -o $(BIN_DIR)/job-api ./cmd/job-api
	$(GO) build -o $(BIN_DIR)/job-scheduler ./cmd/job-scheduler
	$(GO) build -o $(BIN_DIR)/job-worker ./cmd/job-worker

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

run-api:
	$(BIN_DIR)/job-api

run-scheduler:
	$(BIN_DIR)/job-scheduler

run-worker:
	$(BIN_DIR)/job-worker

up:
	docker compose up --build

down:
	docker compose down

clean:
	rm -rf $(BIN_DIR)
