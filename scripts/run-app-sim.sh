#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
simulator="$root/bin/vaultkey-firmware-sim"
application="$root/bin/vaultkey-companion"
runtime_base=${XDG_RUNTIME_DIR:-/tmp}
work=${VAULTKEY_SIM_WORK:-"$runtime_base/vaultkey-companion-sim-$(id -u)"}
port="$work/tty"
log="$work/simulator.log"
pid_file="$work/simulator.pid"
application_pid=""

if [[ ! -x "$simulator" || ! -x "$application" ]]; then
    echo "error: build the application and firmware simulator first" >&2
    exit 1
fi

install -d -m 700 "$work"
: >"$log"

if [[ -f "$pid_file" ]]; then
    existing_pid=""
    IFS= read -r existing_pid <"$pid_file" || true
    if [[ "$existing_pid" =~ ^[0-9]+$ ]] && kill -0 "$existing_pid" 2>/dev/null; then
        echo "error: a firmware simulator is already running as PID $existing_pid" >&2
        exit 1
    fi
    rm -f -- "$pid_file"
fi

coproc FIRMWARE_SIM { exec "$simulator" --link "$port" 2>>"$log"; }
simulator_pid=$FIRMWARE_SIM_PID
printf '%s\n' "$simulator_pid" >"$pid_file"
chmod 600 "$pid_file"

cleanup() {
    if [[ -n "$application_pid" ]] && kill -0 "$application_pid" 2>/dev/null; then
        kill "$application_pid" 2>/dev/null || true
    fi
    if [[ -n "$application_pid" ]]; then
        wait "$application_pid" 2>/dev/null || true
    fi
    if kill -0 "$simulator_pid" 2>/dev/null; then
        kill "$simulator_pid" 2>/dev/null || true
    fi
    wait "$simulator_pid" 2>/dev/null || true
    rm -f -- "$port"
    if [[ -f "$pid_file" ]] && [[ $(<"$pid_file") == "$simulator_pid" ]]; then
        rm -f -- "$pid_file"
    fi
}
trap cleanup EXIT INT TERM

if ! IFS= read -r ready <&"${FIRMWARE_SIM[0]}"; then
    echo "error: firmware simulator did not start" >&2
    cat "$log" >&2
    exit 1
fi
IFS= read -r mode <&"${FIRMWARE_SIM[0]}" || mode=""
if [[ "$ready" != "PORT=$port" ]]; then
    echo "error: unexpected simulator response: $ready" >&2
    cat "$log" >&2
    exit 1
fi

echo "Starting VaultKey Companion with the firmware-backed simulator."
echo "Simulator port: $port"
echo "Close the application to stop and erase the temporary simulated device."
if [[ -n "$mode" ]]; then
    echo "$mode"
fi

VAULTKEY_SIMULATOR_PORT="$port" "$application" "$@" &
application_pid=$!
wait "$application_pid"
