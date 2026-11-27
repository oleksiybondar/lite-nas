#!/usr/bin/env python3
"""Handle allowlisted systemd unit-file operations from a local socket."""

import json
import os
import pwd
import re
import socket
import struct
import subprocess
import sys


MAX_REQUEST_BYTES = 512
UNIT_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.@:\\-]*\.service$")
SERVICE_ACCOUNT = "lite-nas-services-manager"


def _unique_object(pairs: list[tuple[str, object]]) -> dict[str, object]:
    """Reject duplicate JSON object keys rather than silently accepting the last."""
    result: dict[str, object] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def process_request(
    payload: bytes,
    peer_uid: int,
    expected_uid: int,
    run_command=subprocess.run,
) -> bytes:
    """Authorize and run exactly one unit-file action for the manager account."""
    failure = json.dumps({"completed": False}, separators=(",", ":")).encode()
    if peer_uid != expected_uid or not payload.endswith(b"\n") or len(payload) > MAX_REQUEST_BYTES:
        return failure
    try:
        request = json.loads(payload.decode("utf-8"), object_pairs_hook=_unique_object)
    except (UnicodeDecodeError, json.JSONDecodeError, ValueError):
        return failure
    if not isinstance(request, dict) or set(request) != {"action", "unit"}:
        return failure
    action = request["action"]
    unit = request["unit"]
    if action not in ("enable", "disable") or not isinstance(unit, str):
        return failure
    if not 9 <= len(unit) <= 256 or not UNIT_PATTERN.fullmatch(unit):
        return failure

    try:
        result = run_command(
            ["/usr/bin/systemctl", "--system", action, "--", unit],
            check=False,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=20,
            env={"PATH": "/usr/bin:/bin", "LANG": "C"},
        )
    except (OSError, subprocess.TimeoutExpired):
        return failure
    if result.returncode != 0:
        return failure
    return json.dumps({"completed": True}, separators=(",", ":")).encode()


def main() -> int:
    """Validate the socket peer and process one newline-delimited request."""
    connection = None
    try:
        expected_uid = pwd.getpwnam(SERVICE_ACCOUNT).pw_uid
        connection = socket.socket(fileno=os.dup(sys.stdin.fileno()))
        _, peer_uid, _ = struct.unpack("3i", connection.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, 12))
        connection.settimeout(5)
        payload = bytearray()
        while len(payload) <= MAX_REQUEST_BYTES:
            chunk = connection.recv(min(128, MAX_REQUEST_BYTES + 1 - len(payload)))
            if not chunk:
                break
            payload.extend(chunk)
        response = process_request(payload, peer_uid, expected_uid)
    except (KeyError, OSError, struct.error, TimeoutError):
        print("systemd unit-file control request failed", file=sys.stderr)
        response = b'{"completed":false}'
    if response == b'{"completed":false}':
        print("systemd unit-file control request denied or failed", file=sys.stderr)
    if connection is not None:
        try:
            connection.sendall(response + b"\n")
        except OSError:
            print("systemd unit-file control response failed", file=sys.stderr)
        finally:
            connection.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
