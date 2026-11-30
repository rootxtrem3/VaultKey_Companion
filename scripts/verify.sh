#!/usr/bin/env bash
# verify-vaultkey.sh - one-shot compile + test for VaultKey Companion.
#
# Scope: Linux GTK companion and cgo-free CLI. Windows/DLL targets are
# intentionally excluded.
#
# Usage:
#   ./verify-vaultkey.sh            # full: fmt, vet, builds, unit, race, GTK, PTY, firmware sim
#   ./verify-vaultkey.sh --quick    # fmt, vet, builds, unit tests only
#   ./verify-vaultkey.sh --cross    # also cross-build the CLI for linux/darwin arm64
#
# Root selection: current directory, then the script directory, walking up to
# the nearest go.mod. Override with VAULTKEY_ROOT=/path/to/repo.
set -uo pipefail

MODE="full"
CROSS=0
for arg in "$@"; do
  case "$arg" in
    --quick) MODE="quick" ;;
    --cross) CROSS=1 ;;
    -h|--help)
      sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "unknown argument: $arg (try --help)" >&2
      exit 2
      ;;
  esac
done

find_root() {
  local dir="$1"
  while [[ -n "$dir" && "$dir" != "/" ]]; do
    if [[ -f "$dir/go.mod" ]]; then
      printf '%s\n' "$dir"
      return 0
    fi
    dir=$(dirname "$dir")
  done
  return 1
}

ROOT="${VAULTKEY_ROOT:-}"
if [[ -z "$ROOT" ]]; then
  ROOT=$(find_root "$(pwd)") || ROOT=$(find_root "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" 2>/dev/null && pwd)") || {
    echo "error: no go.mod found. Run from the repo or set VAULTKEY_ROOT." >&2
    exit 2
  }
fi
if [[ ! -f "$ROOT/go.mod" ]]; then
  echo "error: $ROOT does not contain go.mod" >&2
  exit 2
fi
cd "$ROOT" || exit 2

echo "VaultKey Companion verification"
echo "root: $ROOT"
echo "mode: $MODE (cross=$CROSS)"
echo "go:   $(go version)"
echo

NAMES=()
RESULTS=()
FAILED=0

record() {
  NAMES+=("$1")
  RESULTS+=("$2")
}

run() {
  local name="$1"
  shift
  printf '\n== %s ==\n' "$name"
  if "$@"; then
    record "$name" "PASS"
  else
    record "$name" "FAIL"
    FAILED=1
  fi
}

skip() {
  printf '\n== %s ==\nSKIP: %s\n' "$1" "$2"
  record "$1" "SKIP"
}

# --- toolchain probes -------------------------------------------------------
HAS_GTK=0
pkg-config --exists gtk4 2>/dev/null && HAS_GTK=1
HAS_XVFB=0
command -v xvfb-run >/dev/null 2>&1 && HAS_XVFB=1
HAS_PY=0
command -v python3 >/dev/null 2>&1 && HAS_PY=1
HAS_OPENSSL=0
pkg-config --exists openssl 2>/dev/null && HAS_OPENSSL=1
FIRMWARE_DIR="${FIRMWARE_DIR:-$ROOT/../VaultKey_Firmware}"
ARDUINOJSON_DIR="${ARDUINOJSON_DIR:-$FIRMWARE_DIR/.pio/libdeps/esp32-s3/ArduinoJson/src}"

# --- checks -----------------------------------------------------------------
run "gofmt" bash -c 'bad=$(gofmt -l . 2>/dev/null); if [[ -n "$bad" ]]; then printf "needs gofmt:\n%s\n" "$bad"; exit 1; fi'

run "go vet" env CGO_ENABLED=1 go vet ./...

run "build CLI (cgo-free)" env CGO_ENABLED=0 go build -trimpath -o bin/vaultkey ./cmd/vaultkey

if [[ "$HAS_GTK" -eq 1 ]]; then
  run "build GTK app" env CGO_ENABLED=1 go build -trimpath -o bin/vaultkey-companion ./cmd/vaultkey-gui
else
  skip "build GTK app" "GTK4 development files not found by pkg-config"
fi

run "unit tests" env CGO_ENABLED=1 go test ./... -count=1

if [[ "$MODE" == "full" ]]; then
  run "race tests" env CGO_ENABLED=1 go test -race ./... -count=1

  if [[ "$HAS_GTK" -eq 1 && "$HAS_XVFB" -eq 1 ]]; then
    run "GTK smoke (Xvfb)" env VAULTKEY_GTK_SMOKE=1 GSK_RENDERER=cairo xvfb-run -a \
      go test ./internal/ui -run '^TestGTKApplicationSmoke$' -count=1
  else
    skip "GTK smoke (Xvfb)" "gtk4 pkg-config or xvfb-run missing"
  fi

  if [[ "$HAS_PY" -eq 1 ]]; then
    run "PTY integration" ./test/integration/run.sh
  else
    skip "PTY integration" "python3 missing"
  fi

  if [[ -f "$FIRMWARE_DIR/src/core/Application.cpp" && -f "$ARDUINOJSON_DIR/ArduinoJson.h" && "$HAS_OPENSSL" -eq 1 ]]; then
    run "firmware-backed simulator" make firmware-sim-test
  else
    skip "firmware-backed simulator" "firmware checkout, ArduinoJson, or OpenSSL dev files missing"
  fi
fi

if [[ "$CROSS" -eq 1 ]]; then
  run "cross-build linux/arm64" env CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
    go build -trimpath -o /tmp/vaultkey-linux-arm64 ./cmd/vaultkey
  run "cross-build darwin/amd64" env CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 \
    go build -trimpath -o /tmp/vaultkey-darwin-amd64 ./cmd/vaultkey
  run "cross-build darwin/arm64" env CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 \
    go build -trimpath -o /tmp/vaultkey-darwin-arm64 ./cmd/vaultkey
fi

# --- summary ----------------------------------------------------------------
echo
echo "================ summary ================"
i=0
while [[ $i -lt ${#NAMES[@]} ]]; do
  printf '%-28s %s\n' "${NAMES[$i]}" "${RESULTS[$i]}"
  i=$((i + 1))
done
echo "========================================="
if [[ "$FAILED" -ne 0 ]]; then
  echo "RESULT: FAIL"
  exit 1
fi
echo "RESULT: PASS"
