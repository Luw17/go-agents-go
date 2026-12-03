APP_NAME := go-agents-go
BIN_DIR := bin
PREFIX_BIN := $(HOME)/.local/bin
PREFIX_APPS := $(HOME)/.local/share/applications
PREFIX_ICONS := $(HOME)/.local/share/icons/hicolor

.PHONY: run build test tidy clean win-icon build-windows release install uninstall

run:
	go run ./cmd/go-agents-go

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP_NAME) ./cmd/go-agents-go

install: build
	@mkdir -p $(PREFIX_BIN) $(PREFIX_APPS) $(PREFIX_ICONS)/512x512/apps $(PREFIX_ICONS)/256x256/apps $(PREFIX_ICONS)/scalable/apps
	install -m 755 $(BIN_DIR)/$(APP_NAME) $(PREFIX_BIN)/$(APP_NAME)
	install -m 644 assets/brand/gag-app-icon.png $(PREFIX_ICONS)/512x512/apps/$(APP_NAME).png
	install -m 644 assets/brand/gag-app-icon-256.png $(PREFIX_ICONS)/256x256/apps/$(APP_NAME).png
	install -m 644 assets/brand/gag-app-icon.svg $(PREFIX_ICONS)/scalable/apps/$(APP_NAME).svg
	sed -e "s|^Exec=.*|Exec=$(PREFIX_BIN)/$(APP_NAME)|" -e "s|^Icon=.*|Icon=$(PREFIX_ICONS)/512x512/apps/$(APP_NAME).png|" assets/packaging/$(APP_NAME).desktop > $(PREFIX_APPS)/$(APP_NAME).desktop
	@command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database $(PREFIX_APPS) || true
	@command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t $(PREFIX_ICONS) || true
	@echo "Instalado em $(PREFIX_BIN)/$(APP_NAME) com ícone e atalho de desktop."

uninstall:
	rm -f $(PREFIX_BIN)/$(APP_NAME)
	rm -f $(PREFIX_APPS)/$(APP_NAME).desktop
	rm -f $(PREFIX_ICONS)/512x512/apps/$(APP_NAME).png
	rm -f $(PREFIX_ICONS)/256x256/apps/$(APP_NAME).png
	rm -f $(PREFIX_ICONS)/scalable/apps/$(APP_NAME).svg
	@command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database $(PREFIX_APPS) || true
	@echo "Removido $(APP_NAME)."

test:
	go test -v -race ./...

tidy:
	go mod tidy

win-icon:
	x86_64-w64-mingw32-windres -O coff -i cmd/go-agents-go/app.rc -o cmd/go-agents-go/resource_windows_amd64.syso

build-windows: win-icon
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc go build -ldflags="-H windowsgui -s -w" -o $(BIN_DIR)/$(APP_NAME).exe ./cmd/go-agents-go

release: win-icon
	@mkdir -p $(BIN_DIR)
	go build -ldflags="-s -w" -o $(BIN_DIR)/$(APP_NAME)-linux-amd64 ./cmd/go-agents-go
	cp $(BIN_DIR)/$(APP_NAME)-linux-amd64 $(BIN_DIR)/$(APP_NAME)
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc go build -ldflags="-H windowsgui -s -w" -o $(BIN_DIR)/$(APP_NAME)-windows-amd64.exe ./cmd/go-agents-go
	cp $(BIN_DIR)/$(APP_NAME)-windows-amd64.exe $(BIN_DIR)/$(APP_NAME).exe
	cd $(BIN_DIR) && sha256sum $(APP_NAME)-linux-amd64 $(APP_NAME)-windows-amd64.exe > SHA256SUMS.txt

clean:
	rm -rf $(BIN_DIR)
