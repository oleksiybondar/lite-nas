#!/usr/bin/env python3
"""Handle authenticated host service-management requests from a local socket."""

import configparser
import json
import os
import pwd
import re
import socket
import stat
import struct
import subprocess
import sys
import tempfile
from pathlib import Path


MAX_REQUEST_BYTES = 16 * 1024
MAX_TARGETS = 32
UNIT_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.@:\\-]*\.service$")
WATCHDOG_UNIT_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.@-]*\.service$")
SERVICE_ACCOUNT = "lite-nas-services-manager"
WATCHDOG_CONFIG_PATH = Path("/etc/lite-nas/service-watchdog.conf")
WATCHDOG_UNIT = "lite-nas-service-watchdog.service"
ENABLEMENT_STATES = {
    "enabled",
    "enabled-runtime",
    "linked",
    "linked-runtime",
    "alias",
    "static",
    "indirect",
    "generated",
    "transient",
    "disabled",
    "masked",
    "masked-runtime",
}


def _unique_object(pairs: list[tuple[str, object]]) -> dict[str, object]:
    """Reject duplicate JSON object keys rather than silently accepting the last."""
    result: dict[str, object] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def _read_watchdog_targets(path: Path) -> tuple[bytes, configparser.ConfigParser, list[dict[str, object]]]:
    """Read and validate the currently persisted Watchdog target configuration."""
    metadata = path.lstat()
    if not stat.S_ISREG(metadata.st_mode):
        raise ValueError("Watchdog configuration is not a regular file")
    original = path.read_bytes()
    parser = configparser.ConfigParser(interpolation=None, strict=True)
    parser.read_string(original.decode("utf-8"))
    if not parser.has_section("watchdog"):
        raise ValueError("Watchdog configuration has no watchdog section")
    raw_units = parser.get("watchdog", "units", fallback="").strip()
    names = [name.strip() for name in raw_units.split(",") if name.strip()]
    if len(names) > MAX_TARGETS or len(names) != len(set(names)):
        raise ValueError("Watchdog target list is invalid")
    targets = []
    for name in names:
        if not 9 <= len(name) <= 256 or not WATCHDOG_UNIT_PATTERN.fullmatch(name):
            raise ValueError("Watchdog target unit is invalid")
        section_name = f"unit.{name}"
        if not parser.has_section(section_name):
            raise ValueError("Watchdog target policy is missing")
        section = parser[section_name]
        desired_state = section.get("expected_state", "running").strip()
        expected_enablement = section.get("expected_enablement", "").strip()
        recover = section.getboolean("recover")
        if desired_state not in {"running", "stopped"}:
            raise ValueError("Watchdog target state is invalid")
        if expected_enablement and expected_enablement not in ENABLEMENT_STATES:
            raise ValueError("Watchdog target enablement is invalid")
        targets.append(
            {
                "unit": name,
                "desired_state": desired_state,
                "expected_enablement": expected_enablement,
                "recover": recover,
            }
        )
    return original, parser, targets


def _validate_targets(value: object) -> list[dict[str, object]]:
    """Validate a complete target replacement without accepting coercions."""
    if not isinstance(value, list) or len(value) > MAX_TARGETS:
        raise ValueError("Watchdog target list is invalid")
    targets = []
    seen = set()
    for target in value:
        if not isinstance(target, dict):
            raise ValueError("Watchdog target is invalid")
        keys = set(target)
        if keys not in (
            {"unit", "desired_state", "recover"},
            {"unit", "desired_state", "expected_enablement", "recover"},
        ):
            raise ValueError("Watchdog target fields are invalid")
        unit = target["unit"]
        desired_state = target["desired_state"]
        expected_enablement = target.get("expected_enablement", "")
        recover = target["recover"]
        if (
            not isinstance(unit, str)
            or not 9 <= len(unit) <= 256
            or not WATCHDOG_UNIT_PATTERN.fullmatch(unit)
            or unit in seen
        ):
            raise ValueError("Watchdog target unit is invalid or duplicated")
        if desired_state not in {"running", "stopped"}:
            raise ValueError("Watchdog target state is invalid")
        if not isinstance(expected_enablement, str) or (
            expected_enablement and expected_enablement not in ENABLEMENT_STATES
        ):
            raise ValueError("Watchdog target enablement is invalid")
        if not isinstance(recover, bool):
            raise ValueError("Watchdog recovery policy is invalid")
        seen.add(unit)
        targets.append(
            {
                "unit": unit,
                "desired_state": desired_state,
                "expected_enablement": expected_enablement,
                "recover": recover,
            }
        )
    return targets


def _write_watchdog_config(path: Path, parser: configparser.ConfigParser, targets: list[dict[str, object]]) -> None:
    """Atomically persist target policies while retaining unrelated config."""
    metadata = path.stat()
    requested_names = {str(target["unit"]) for target in targets}
    old_targets = {
        target["unit"]: target for target in _read_watchdog_targets(path)[2]
    }
    parser["watchdog"]["units"] = ",".join(str(target["unit"]) for target in targets)
    for section_name in list(parser.sections()):
        if section_name.startswith("unit.") and section_name[5:] not in requested_names:
            parser.remove_section(section_name)
    for target in targets:
        unit = str(target["unit"])
        section_name = f"unit.{unit}"
        if not parser.has_section(section_name):
            parser.add_section(section_name)
        section = parser[section_name]
        section["expected_state"] = str(target["desired_state"])
        section["recover"] = "true" if target["recover"] else "false"
        previous = old_targets.get(unit)
        if target["expected_enablement"]:
            section["expected_enablement"] = str(target["expected_enablement"])
        elif previous and previous["expected_enablement"]:
            section["expected_enablement"] = str(previous["expected_enablement"])
        else:
            section.pop("expected_enablement", None)
        if previous is None and not section.get("critical"):
            section["critical"] = "false"

    file_descriptor, temporary_path = tempfile.mkstemp(prefix=".service-watchdog.", dir=path.parent)
    try:
        with os.fdopen(file_descriptor, "w", encoding="utf-8") as stream:
            parser.write(stream)
            stream.flush()
            os.fsync(stream.fileno())
        os.chown(temporary_path, metadata.st_uid, metadata.st_gid)
        os.chmod(temporary_path, stat.S_IMODE(metadata.st_mode))
        os.replace(temporary_path, path)
        directory_descriptor = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory_descriptor)
        finally:
            os.close(directory_descriptor)
    except Exception:
        try:
            os.unlink(temporary_path)
        except FileNotFoundError:
            pass
        raise


def _restore_watchdog_config(path: Path, original: bytes) -> None:
    """Atomically restore the exact prior file after a failed Watchdog restart."""
    metadata = path.stat()
    file_descriptor, temporary_path = tempfile.mkstemp(prefix=".service-watchdog.", dir=path.parent)
    try:
        with os.fdopen(file_descriptor, "wb") as stream:
            stream.write(original)
            stream.flush()
            os.fsync(stream.fileno())
        os.chown(temporary_path, metadata.st_uid, metadata.st_gid)
        os.chmod(temporary_path, stat.S_IMODE(metadata.st_mode))
        os.replace(temporary_path, path)
        directory_descriptor = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory_descriptor)
        finally:
            os.close(directory_descriptor)
    except Exception:
        try:
            os.unlink(temporary_path)
        except FileNotFoundError:
            pass
        raise


def process_request(
    payload: bytes,
    peer_uid: int,
    expected_uid: int,
    run_command=subprocess.run,
    config_path: Path = WATCHDOG_CONFIG_PATH,
) -> bytes:
    """Authorize and handle one fixed host service-management operation."""
    failure = json.dumps({"completed": False}, separators=(",", ":")).encode()
    if peer_uid != expected_uid or not payload.endswith(b"\n") or len(payload) > MAX_REQUEST_BYTES:
        return failure
    try:
        request = json.loads(payload.decode("utf-8"), object_pairs_hook=_unique_object)
    except (UnicodeDecodeError, json.JSONDecodeError, ValueError):
        return failure
    if not isinstance(request, dict) or not isinstance(request.get("action"), str):
        return failure
    action = request["action"]
    if action in ("enable", "disable"):
        if set(request) != {"action", "unit"} or not isinstance(request["unit"], str):
            return failure
        unit = request["unit"]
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

    if action == "watchdog-get":
        if set(request) != {"action"}:
            return failure
        try:
            _, _, targets = _read_watchdog_targets(config_path)
        except (OSError, UnicodeDecodeError, configparser.Error, ValueError):
            return failure
        return json.dumps({"completed": True, "targets": targets}, separators=(",", ":")).encode()

    if action != "watchdog-update" or set(request) != {"action", "targets"}:
        return failure
    try:
        targets = _validate_targets(request["targets"])
        original, parser, current_targets = _read_watchdog_targets(config_path)
        if targets == current_targets:
            return json.dumps({"completed": True}, separators=(",", ":")).encode()
        _write_watchdog_config(config_path, parser, targets)
    except (OSError, UnicodeDecodeError, configparser.Error, ValueError, TypeError):
        return failure

    try:
        result = run_command(
            ["/usr/bin/systemctl", "--system", "restart", "--", WATCHDOG_UNIT],
            check=False,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=25,
            env={"PATH": "/usr/bin:/bin", "LANG": "C"},
        )
    except (OSError, subprocess.TimeoutExpired):
        result = None
    if result is not None and result.returncode == 0:
        return json.dumps({"completed": True}, separators=(",", ":")).encode()

    try:
        _restore_watchdog_config(config_path, original)
        rollback = run_command(
            ["/usr/bin/systemctl", "--system", "restart", "--", WATCHDOG_UNIT],
            check=False,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=25,
            env={"PATH": "/usr/bin:/bin", "LANG": "C"},
        )
        if rollback.returncode != 0:
            print("Watchdog restart after configuration rollback failed", file=sys.stderr)
    except (OSError, UnicodeDecodeError, configparser.Error, ValueError, subprocess.TimeoutExpired):
        print("Watchdog configuration rollback failed", file=sys.stderr)
    return failure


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
