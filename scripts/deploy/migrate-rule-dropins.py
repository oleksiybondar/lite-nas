#!/usr/bin/env python3
"""Move an installed monolithic rules file into subsystem drop-ins once.

Installed values win for matching IDs while newly packaged IDs remain active.
Unknown local IDs go into local.json, and the original file is archived.
"""

import json
import os
import re
import stat
import sys
import tempfile
from pathlib import Path


def migrate(legacy: Path, packaged: Path, target: Path) -> None:
    """Create complete drop-ins before a package config copy seeds the target."""
    if not legacy.is_file() or target.exists():
        return
    document = json.loads(legacy.read_text(encoding="utf-8"))
    if any(source.get("format") == "rsyslog_auth" for source in document.get("sources", [])):
        backup = legacy.with_name(legacy.name + ".pre-rsyslog-socket")
        if backup.exists():
            raise FileExistsError(backup)
        legacy.rename(backup)
        return

    fragments = {}
    owners = {}
    for path in sorted(packaged.glob("*.json")):
        fragment = json.loads(path.read_text(encoding="utf-8"))
        fragments[path.name] = fragment
        for key, values in fragment.items():
            if isinstance(values, list):
                for entry in values:
                    owners[(key, entry["id"])] = path.name

    local = {}
    for key, value in document.items():
        if not isinstance(value, list):
            fragments["common.json"][key] = value
            continue
        for entry in value:
            filename = owners.get((key, entry["id"]), "local.json")
            destination = local if filename == "local.json" else fragments[filename]
            values = destination.setdefault(key, [])
            for index, current in enumerate(values):
                if current["id"] == entry["id"]:
                    values[index] = entry
                    break
            else:
                values.append(entry)
    if local:
        fragments["local.json"] = local

    backup = legacy.with_name(legacy.name + ".pre-dropins")
    if backup.exists():
        raise FileExistsError(backup)
    with tempfile.TemporaryDirectory(prefix=".rules-dropins-", dir=target.parent) as temporary:
        staged = Path(temporary) / target.name
        staged.mkdir(mode=0o750)
        for filename, fragment in fragments.items():
            (staged / filename).write_text(json.dumps(fragment, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        os.replace(staged, target)
    legacy.rename(backup)


def repair_rule_drift(packaged: Path, target: Path) -> None:
    """Repair known deployed rules without replacing valid operator settings."""
    service = packaged.parent.name
    if service not in {"log-analysis", "security-automation"} or not target.is_dir():
        return
    packaged_documents = [
        json.loads(path.read_text(encoding="utf-8")) for path in sorted(packaged.glob("*.json"))
    ]
    default_prefix = next(
        (doc["event_id_prefix"] for doc in packaged_documents if "event_id_prefix" in doc), ""
    )
    packaged_prefixes = {
        instance["id"]: instance.get("event_id_prefix", default_prefix)
        for doc in packaged_documents for instance in doc.get("instances", [])
    }
    recovery_id = "service_recovery_failure"
    old_steps = [
        {
            "type": "system",
            "id_prefix": prefix,
            "message": {"regex": "unit (?P<unit_name>[A-Za-z0-9_.-]+)"},
        }
        for prefix in ("watchdog", "syssvc")
    ]
    new_steps = next(
        (rule["steps"] for doc in packaged_documents for rule in doc.get("rules", [])
         if rule["id"] == recovery_id), None
    )

    updates = {}
    for path in sorted(target.glob("*.json")):
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"{path}: expected a regular rule file")
        original = path.read_text(encoding="utf-8")
        document = json.loads(original)
        if service == "log-analysis":
            for entry in [document, *document.get("instances", [])]:
                prefix = entry.get("event_id_prefix", "")
                if isinstance(prefix, str) and (not prefix or re.fullmatch(r"[A-Za-z0-9]{1,8}", prefix)):
                    continue
                replacement = default_prefix if entry is document else packaged_prefixes.get(entry.get("id"), "")
                if not re.fullmatch(r"[A-Za-z0-9]{1,8}", replacement):
                    raise ValueError(f"{path}: invalid event_id_prefix for {entry.get('id', 'default')}")
                entry["event_id_prefix"] = replacement
                updates[path] = document
        elif new_steps is not None:
            for rule in document.get("rules", []):
                if rule.get("id") == recovery_id and rule.get("steps") == old_steps:
                    rule["steps"] = new_steps
                    updates[path] = document

    for path, document in updates.items():
        metadata = path.stat()
        with tempfile.TemporaryDirectory(prefix=".repair-rules-", dir=target) as temporary:
            staged = Path(temporary) / path.name
            staged.write_text(json.dumps(document, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            if (staged.stat().st_uid, staged.stat().st_gid) != (metadata.st_uid, metadata.st_gid):
                os.chown(staged, metadata.st_uid, metadata.st_gid)
            staged.chmod(stat.S_IMODE(metadata.st_mode))
            os.replace(staged, path)
        print(f"Updated {path}")


def main() -> int:
    """Accept only the three deployment paths supplied by the caller."""
    if len(sys.argv) != 4:
        raise ValueError("usage: migrate-rule-dropins.py LEGACY|--repair-rule-drift PACKAGED_DIR TARGET_DIR")
    if sys.argv[1] == "--repair-rule-drift":
        repair_rule_drift(Path(sys.argv[2]), Path(sys.argv[3]))
    else:
        migrate(*(Path(argument) for argument in sys.argv[1:]))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
