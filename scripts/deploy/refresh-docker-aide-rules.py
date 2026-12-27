#!/usr/bin/env python3
"""Write AIDE rules for installed immutable Docker image layers.

Run after image loads or builds. The rule file is stable between approved
image changes; AIDE reports unexpected layer additions, removals, or edits.
"""

import os
import re
import tempfile
from pathlib import Path


CLASSIC_LAYERS = Path("/var/lib/docker/image/overlay2/layerdb/sha256")
CLASSIC_DATA = Path("/var/lib/docker/overlay2")
TEMPLATE = Path(__file__).resolve().parents[2] / "configs/etc/aide/aide.conf.d/86_litenas_docker_images"
TARGET = Path("/etc/aide/aide.conf.d/86_litenas_docker_images")
LAYER_ID = re.compile(r"[0-9a-f]{64}\Z")
SHORT_LINK_ID = re.compile(r"[A-Za-z0-9]{26}\Z")


def classic_image_rules(layerdb: Path, data_root: Path) -> list[str]:
    """Select only overlay2 layers named by Docker's image layer database."""
    if not layerdb.exists():
        return []
    if layerdb.is_symlink() or data_root.is_symlink():
        raise ValueError("Docker image storage path must not be a symlink")
    rules = set()
    with os.scandir(layerdb) as entries:
        for entry in entries:
            if not LAYER_ID.fullmatch(entry.name) or not entry.is_dir(follow_symlinks=False):
                continue
            identifier_file = layerdb / entry.name / "cache-id"
            if identifier_file.is_symlink() or not identifier_file.is_file():
                raise ValueError(f"image layer {entry.name} has no regular cache-id")
            if identifier_file.stat().st_size > 128:
                raise ValueError(f"image layer {entry.name} has oversized cache-id")
            identifier = identifier_file.read_text(encoding="ascii").strip()
            if not LAYER_ID.fullmatch(identifier):
                raise ValueError(f"image layer {entry.name} has invalid cache-id")
            layer = data_root / identifier
            content = layer / "diff"
            if not content.is_dir() or content.is_symlink():
                raise ValueError(f"image layer {entry.name} has no regular diff directory")
            rules.add(f"{layer}/diff(/.*)?$ LiteNASDockerImage")
            rules.add(f"{layer}/(link|lower)$ f LiteNASDockerImage")
            link_file = layer / "link"
            if link_file.is_file() and not link_file.is_symlink():
                if link_file.stat().st_size > 128:
                    raise ValueError(f"image layer {entry.name} has oversized link ID")
                short_id = link_file.read_text(encoding="ascii").strip()
                if not SHORT_LINK_ID.fullmatch(short_id):
                    raise ValueError(f"image layer {entry.name} has invalid link ID")
                rules.add(f"{data_root}/l/{short_id}$ l LiteNASDockerImage")
    return sorted(rules)


def refresh(template: Path, target: Path, layerdb: Path, data_root: Path) -> None:
    """Atomically install the template plus the current committed layer paths."""
    if target.parent.is_symlink() or not target.parent.is_dir():
        raise ValueError("AIDE drop-in directory must be a real directory")
    content = template.read_text(encoding="utf-8")
    rules = classic_image_rules(layerdb, data_root)
    if rules:
        content += "\n".join(rules) + "\n"
    if target.is_symlink() or (target.exists() and not target.is_file()):
        raise ValueError("AIDE Docker drop-in must be a regular file")
    if target.exists() and target.read_text(encoding="utf-8") == content:
        return
    descriptor, temporary = tempfile.mkstemp(prefix=".docker-images-", dir=target.parent)
    try:
        with os.fdopen(descriptor, "w", encoding="utf-8") as stream:
            stream.write(content)
            stream.flush()
            os.fsync(stream.fileno())
        os.chmod(temporary, 0o644)
        os.replace(temporary, target)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def main() -> None:
    """Refresh the fixed host AIDE drop-in from repository-owned policy."""
    refresh(TEMPLATE, TARGET, CLASSIC_LAYERS, CLASSIC_DATA)


if __name__ == "__main__":
    main()
