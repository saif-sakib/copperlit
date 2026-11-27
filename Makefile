.PHONY: build build-windows test test-cross sync-pwa check-pwa install uninstall clean

BINARY := desktop/build/bin/upsolve-tracker
WEBKIT_TAG := $(shell pkg-config --exists webkit2gtk-4.1 2>/dev/null && echo ",webkit2_41")
BUILD_TAGS := desktop,production$(WEBKIT_TAG)
LDFLAGS := -s -w

all: build

sync-pwa:
	mkdir -p desktop/internal/remote/pwa
	cp desktop/build/appicon.png docs/icon.png
	cp docs/index.html docs/app.css docs/sync.js docs/app.js docs/sw.js desktop/internal/remote/pwa/

check-pwa:
	cmp -s desktop/build/appicon.png docs/icon.png
	for f in index.html app.css sync.js app.js sw.js; do diff -u "docs/$$f" "desktop/internal/remote/pwa/$$f"; done

frontend: sync-pwa
	cd desktop/frontend && ([ -d node_modules ] || npm install) && npx tsc --noEmit && npm run build

build: frontend
	mkdir -p desktop/build/bin
	cd desktop && go build -tags "$(BUILD_TAGS)" -ldflags="$(LDFLAGS)" -o build/bin/upsolve-tracker .

build-windows: frontend
	mkdir -p desktop/dist
	cd desktop && go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,arm64
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags "desktop,production" -ldflags="-s -w -H=windowsgui" -o dist/upsolve-tracker-windows-amd64.exe .
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -tags "desktop,production" -ldflags="-s -w -H=windowsgui" -o dist/upsolve-tracker-windows-arm64.exe .
	rm -f desktop/rsrc_windows_*.syso

test: check-pwa
	cd desktop && go test -v ./internal/...
	cd desktop/frontend && ([ -d node_modules ] || npm install) && npx tsc --noEmit

test-cross: test
	cd desktop && go vet ./...
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go vet ./...
	$(MAKE) build-windows

install:
	./install.sh --from-source

uninstall:
	rm -f "$$HOME/.local/bin/upsolve-tracker"
	rm -f "$$HOME/.local/share/applications/upsolve-tracker.desktop"
	rm -f "$$HOME/.local/share/icons/hicolor/scalable/apps/upsolve-tracker.svg"
	rm -f "$$HOME/.local/share/icons/hicolor/256x256/apps/upsolve-tracker.png"
	@echo "Uninstalled upsolve-tracker from ~/.local."

clean:
	rm -rf desktop/build/bin desktop/dist desktop/frontend/dist desktop/rsrc_windows_*.syso
