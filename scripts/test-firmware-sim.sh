#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
simulator="$root/bin/vaultkey-firmware-sim"
client="$root/bin/vaultkey"

coproc FIRMWARE_SIM { exec "$simulator"; }
simulator_pid=$FIRMWARE_SIM_PID
cleanup() {
    if kill -0 "$simulator_pid" 2>/dev/null; then
        kill "$simulator_pid" 2>/dev/null || true
    fi
    wait "$simulator_pid" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

IFS= read -r ready <&"${FIRMWARE_SIM[0]}"
IFS= read -r mode <&"${FIRMWARE_SIM[0]}"
port=${ready#PORT=}
if [[ "$ready" == "$port" || "$mode" != "MODE=firmware-backed-host-simulation" ]]; then
    echo "firmware simulator did not report a valid port" >&2
    exit 1
fi

status=$($client --port "$port" status)
grep -q 'Locked:        no' <<<"$status"
grep -q 'CDC auth:      yes' <<<"$status"
grep -q 'Entries:       3 credential(s), 2 TOTP' <<<"$status"

credential=$(printf 'temporary-test-password\n' |
    "$client" --port "$port" add-credential \
        --service 'Firmware Simulator Test' --username 'sim-user' \
        --password-stdin --json)
credential_id=$(python3 -c \
    'import json,sys; print(json.load(sys.stdin)["entry_id"])' <<<"$credential")

totp=$(printf '%s\n' \
    'otpauth://totp/Simulator%3Atest?secret=JBSWY3DPEHPK3PXP&issuer=Simulator&algorithm=SHA1&digits=6&period=30' |
    "$client" --port "$port" add-totp --uri-stdin --json)
totp_id=$(python3 -c \
    'import json,sys; print(json.load(sys.stdin)["entry_id"])' <<<"$totp")

printf 'updated-test-password\n' |
    "$client" --port "$port" update-credential "$credential_id" \
        --service 'Firmware Simulator Updated' --username 'updated-user' \
        --url 'https://simulator.test' --notes 'updated in simulator' \
        --password-stdin >/dev/null

listing=$($client --port "$port" list --query Simulator)
grep -q 'Firmware Simulator Updated' <<<"$listing"
grep -q 'Simulator' <<<"$listing"

python3 - "$port" "$credential_id" "$totp_id" <<'PY'
import json
import os
import select
import sys
import termios

port, credential_id, totp_id = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
fd = os.open(port, os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
settings = termios.tcgetattr(fd)
settings[0] = settings[1] = settings[3] = 0
settings[2] |= termios.CLOCAL | termios.CREAD
settings[6][termios.VMIN] = 1
settings[6][termios.VTIME] = 0
termios.tcsetattr(fd, termios.TCSANOW, settings)
buffer = b""

def request(request_id, command, entry_id, expected_error=None):
    global buffer
    payload = {"v": 1, "id": str(request_id), "cmd": command,
               "entry_id": entry_id}
    os.write(fd, json.dumps(payload, separators=(",", ":")).encode() + b"\n")
    while b"\n" not in buffer:
        readable, _, _ = select.select([fd], [], [], 3)
        if not readable:
            raise RuntimeError("simulator detail request timed out")
        buffer += os.read(fd, 65536)
    line, buffer = buffer.split(b"\n", 1)
    response = json.loads(line)
    if expected_error is not None:
        assert not response.get("ok") and response.get("error") == expected_error, response
    elif not response.get("ok"):
        raise RuntimeError(f"simulator detail request failed: {response}")
    return response

credential = request(1, "GET_CREDENTIAL", credential_id)
assert credential["username"] == "updated-user"
assert credential["password"] == "updated-test-password"
assert credential["url"] == "https://simulator.test"
assert credential["notes"] == "updated in simulator"
totp = request(2, "SIM_GET_TOTP", totp_id)
assert totp["secret"] == "JBSWY3DPEHPK3PXP"
assert len(totp["code"]) in (6, 8)
assert 0 <= totp["remaining"] <= totp["period"]
os.close(fd)
PY

"$client" --port "$port" delete --type credential --id "$credential_id" --yes >/dev/null
"$client" --port "$port" delete --type totp --id "$totp_id" --yes >/dev/null
"$client" --port "$port" time set >/dev/null
"$client" --port "$port" lock >/dev/null

locked=$($client --port "$port" status)
grep -q 'Locked:        yes' <<<"$locked"
grep -q 'CDC auth:      no' <<<"$locked"

python3 - "$port" "$credential_id" <<'PY'
import json
import os
import select
import sys
import termios

fd = os.open(sys.argv[1], os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
settings = termios.tcgetattr(fd)
settings[0] = settings[1] = settings[3] = 0
settings[2] |= termios.CLOCAL | termios.CREAD
settings[6][termios.VMIN] = 1
settings[6][termios.VTIME] = 0
termios.tcsetattr(fd, termios.TCSANOW, settings)
payload = {"v": 1, "id": "3", "cmd": "GET_CREDENTIAL",
           "entry_id": int(sys.argv[2])}
os.write(fd, json.dumps(payload, separators=(",", ":")).encode() + b"\n")
readable, _, _ = select.select([fd], [], [], 3)
assert readable, "locked GET_CREDENTIAL timed out"
response = json.loads(os.read(fd, 65536).split(b"\n", 1)[0])
assert response.get("ok") is False and response.get("error") == "device_locked", response
os.close(fd)
PY

echo "firmware-backed simulator checks passed"
