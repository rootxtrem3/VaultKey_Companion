SHELL := /bin/bash
GO ?= go
CXX ?= c++
PREFIX ?= /usr/local
DESTDIR ?=
FIRMWARE_DIR ?= ../VaultKey_Firmware
ARDUINOJSON_DIR ?= $(FIRMWARE_DIR)/.pio/libdeps/esp32-s3/ArduinoJson/src
FIRMWARE_COMMIT ?= $(shell git -C '$(FIRMWARE_DIR)' rev-parse --short HEAD 2>/dev/null || echo unknown)
VERSION ?= 0.1.1
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)

.PHONY: all build app firmware-sim firmware-sim-test app-sim test app-test app-smoke race vet fmt check verify integration release install uninstall clean

all: build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/vaultkey ./cmd/vaultkey

app:
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/vaultkey-companion ./cmd/vaultkey-gui

FIRMWARE_SIM_SOURCES := \
	$(FIRMWARE_DIR)/src/core/Application.cpp \
	$(FIRMWARE_DIR)/src/usb/USBProtocol.cpp \
	$(FIRMWARE_DIR)/src/security/Authentication.cpp \
	$(FIRMWARE_DIR)/src/security/Crypto.cpp \
	$(FIRMWARE_DIR)/src/vault/CredentialManager.cpp \
	$(FIRMWARE_DIR)/src/vault/RecordCodec.cpp \
	$(FIRMWARE_DIR)/src/authenticator/OTPManager.cpp \
	$(FIRMWARE_DIR)/src/authenticator/OtpAuth.cpp \
	$(FIRMWARE_DIR)/src/authenticator/TOTP.cpp \
	$(FIRMWARE_DIR)/src/authenticator/HOTP.cpp \
	$(FIRMWARE_DIR)/src/core/TimeUtils.cpp

firmware-sim:
	@test -f '$(FIRMWARE_DIR)/src/core/Application.cpp' || { echo "Firmware source not found at $(FIRMWARE_DIR)" >&2; exit 1; }
	@test -f '$(ARDUINOJSON_DIR)/ArduinoJson.h' || { echo "ArduinoJson not found at $(ARDUINOJSON_DIR)" >&2; exit 1; }
	@pkg-config --exists openssl || { echo "OpenSSL development files were not found by pkg-config" >&2; exit 1; }
	mkdir -p bin
	$(CXX) -std=gnu++17 -O2 -pthread -Wall -Wextra -Werror=return-type \
		-DVAULTKEY_HOST_TEST=1 \
		'-DVAULTKEY_FIRMWARE_VERSION="0.1.0-prototype-host-sim+$(FIRMWARE_COMMIT)"' \
		'-DVAULTKEY_HARDWARE_VERSION="rev-D-host-sim"' \
		-Itools/firmware-sim/shims -I'$(FIRMWARE_DIR)/include' -I'$(ARDUINOJSON_DIR)' \
		-include tools/firmware-sim/shims/ArduinoJsonNullDefault.h \
		tools/firmware-sim/main.cpp $(FIRMWARE_SIM_SOURCES) \
		$$(pkg-config --cflags --libs openssl) -o bin/vaultkey-firmware-sim

app-sim: app firmware-sim
	./scripts/run-app-sim.sh

firmware-sim-test: build firmware-sim
	./scripts/test-firmware-sim.sh

test:
	$(GO) test ./... -count=1

app-test:
	CGO_ENABLED=1 $(GO) test ./internal/ui ./internal/uistate ./internal/config ./internal/usbdev -count=1

app-smoke:
	VAULTKEY_GTK_SMOKE=1 GSK_RENDERER=cairo xvfb-run -a $(GO) test ./internal/ui -run '^TestGTKApplicationSmoke$$' -count=1

race:
	$(GO) test -race ./... -count=1

vet:
	$(GO) vet ./...

fmt:
	@files=$$(gofmt -l .); \
	if [ -n "$$files" ]; then \
		echo "gofmt needed:"; echo "$$files"; exit 1; \
	fi

check: fmt vet test race

verify:
	./scripts/verify.sh

integration:
	./test/integration/run.sh

release:
	./scripts/build-release.sh

install: app
	install -Dm755 bin/vaultkey-companion '$(DESTDIR)$(PREFIX)/bin/vaultkey-companion'
	install -Dm644 data/io.github.rootxtrem3.VaultKeyCompanion.desktop '$(DESTDIR)$(PREFIX)/share/applications/io.github.rootxtrem3.VaultKeyCompanion.desktop'
	@if command -v update-desktop-database >/dev/null 2>&1; then \
		update-desktop-database '$(DESTDIR)$(PREFIX)/share/applications'; \
	fi

uninstall:
	rm -f '$(DESTDIR)$(PREFIX)/bin/vaultkey-companion'
	rm -f '$(DESTDIR)$(PREFIX)/share/applications/io.github.rootxtrem3.VaultKeyCompanion.desktop'
	@if command -v update-desktop-database >/dev/null 2>&1; then \
		update-desktop-database '$(DESTDIR)$(PREFIX)/share/applications'; \
	fi

clean:
	rm -rf bin dist
