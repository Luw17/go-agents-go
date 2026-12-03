APP_NAME := go-agents-go
BIN_DIR := bin

.PHONY: run build test tidy clean build-windows

run:
	go run ./cmd/go-agents-go

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP_NAME) ./cmd/go-agents-go

test:
	go test -v -race ./...

tidy:
	go mod tidy

build-windows:
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc go build -ldflags="-H windowsgui -s -w" -o $(BIN_DIR)/$(APP_NAME).exe ./cmd/go-agents-go

clean:
	rm -rf $(BIN_DIR)
