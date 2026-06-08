.PHONY: build run test tidy lint

BINARY=bin/openswitch

build:
	go build -o $(BINARY) ./cmd/openswitch
	go build -o bin/sipcall ./cmd/sipcall
	go build -o bin/webrtccall ./cmd/webrtccall

run: build
	./$(BINARY) -config configs/config.yaml

test:
	go test ./...

tidy:
	go mod tidy
