.PHONY: all build build-windows frontend test test-cross test-pwa sync-pwa check-pwa install uninstall clean test-android build-android build-android-release bundle-android-release install-android

BINARY := desktop/build/bin/copperlit
WEBKIT_TAG := $(shell pkg-config --exists webkit2gtk-4.1 2>/dev/null && echo ",webkit2_41")
BUILD_TAGS := desktop,production$(WEBKIT_TAG)
LDFLAGS := -s -w
PWA_FILES := index.html app.css sync.js app.js sw.js manifest.webmanifest icon-192.png icon-512.png
ANDROID_HOME ?= $(HOME)/Android/Sdk
ANDROID_JAVA_HOME := $(if $(wildcard /usr/lib/jvm/java-21-openjdk/bin/javac),/usr/lib/jvm/java-21-openjdk,$(JAVA_HOME))
ANDROID_ENV := ANDROID_HOME="$(ANDROID_HOME)" $(if $(ANDROID_JAVA_HOME),JAVA_HOME="$(ANDROID_JAVA_HOME)",)

all: build

sync-pwa:
	mkdir -p desktop/internal/remote/pwa
	cp desktop/build/appicon.png docs/icon.png
	cp $(addprefix docs/,$(PWA_FILES)) desktop/internal/remote/pwa/

check-pwa:
	cmp -s desktop/build/appicon.png docs/icon.png
	for f in $(PWA_FILES); do diff -u "docs/$$f" "desktop/internal/remote/pwa/$$f" || exit; done

frontend:
	cd desktop/frontend && npm ci && npm run typecheck && npm run build

build: check-pwa frontend
	mkdir -p desktop/build/bin
	cd desktop && go build -tags "$(BUILD_TAGS)" -ldflags="$(LDFLAGS)" -o build/bin/copperlit .

build-windows: check-pwa frontend
	mkdir -p desktop/dist
	set -e; cd desktop; \
		trap 'rm -f rsrc_windows_amd64.syso rsrc_windows_arm64.syso' EXIT; \
		go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,arm64; \
		for arch in amd64 arm64; do \
			CGO_ENABLED=0 GOOS=windows GOARCH=$$arch go build -tags "desktop,production" \
				-ldflags="-s -w -H=windowsgui" -o "dist/copperlit-windows-$$arch.exe" .; \
		done

test-pwa: check-pwa
	for f in docs/*.js; do node --check "$$f" || exit; done
	node --test tests/mobile-sync.test.cjs

test: frontend test-pwa
	cd desktop && go test ./...

test-cross: test build-windows
	cd desktop && go vet ./...
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go vet ./...

install:
	./install.sh --from-source

uninstall:
	rm -f "$$HOME/.local/bin/copperlit"
	rm -f "$$HOME/.local/share/applications/copperlit.desktop"
	rm -f "$$HOME/.local/share/icons/hicolor/scalable/apps/copperlit.svg"
	rm -f "$$HOME/.local/share/icons/hicolor/256x256/apps/copperlit.png"
	@if [ "$$(readlink "$$HOME/.local/bin/upsolve-tracker")" = copperlit ]; then rm -f "$$HOME/.local/bin/upsolve-tracker"; fi
	@if grep -qsFx 'Name=Copperlit' "$$HOME/.local/share/applications/upsolve-tracker.desktop"; then rm -f "$$HOME/.local/share/applications/upsolve-tracker.desktop"; fi
	@echo "Uninstalled copperlit from ~/.local."

clean:
	rm -rf desktop/build/bin desktop/dist desktop/out desktop/frontend/dist desktop/rsrc_windows_*.syso

test-android:
	cd android && $(ANDROID_ENV) ./gradlew testDebugUnitTest

build-android:
	cd android && $(ANDROID_ENV) ./gradlew assembleDebug

build-android-release:
	cd android && $(ANDROID_ENV) ./gradlew assembleRelease

bundle-android-release:
	cd android && $(ANDROID_ENV) ./gradlew bundleRelease

install-android: build-android-release
	"$(ANDROID_HOME)/platform-tools/adb" install -r android/app/build/outputs/apk/release/app-release.apk
