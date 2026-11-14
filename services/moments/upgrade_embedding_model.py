"""Download and activate a compatible latest upstream ONNX embedding revision."""

import hashlib
import os
import pathlib
import re
import shutil
import uuid
from contextlib import contextmanager

import embed_text
import install_e5_model
import install_embedding_model

UPSTREAM_MODELS = {
    "e5": install_e5_model,
    "embeddinggemma": install_embedding_model,
}
MAX_MODEL_FILE_BYTES = 500 * 1024 * 1024
SMOKE_TEXTS = {
    "e5": [
        "query: маленька дівчинка і квіти",
        "passage: a little girl holding flowers",
        "passage: a mountain road",
    ],
    "embeddinggemma": [
        "task: search result | query: маленька дівчинка і квіти",
        "title: none | text: a little girl holding flowers",
        "title: none | text: a mountain road",
    ],
}


@contextmanager
def _enable_model_downloads():
    """Temporarily allow the fixed public model repositories to use HTTPS."""
    previous_hub = os.environ.get("HF_HUB_OFFLINE")
    previous_transformers = os.environ.get("TRANSFORMERS_OFFLINE")
    os.environ["HF_HUB_OFFLINE"] = "0"
    os.environ["TRANSFORMERS_OFFLINE"] = "0"
    try:
        yield
    finally:
        if previous_hub is None:
            os.environ.pop("HF_HUB_OFFLINE", None)
        else:
            os.environ["HF_HUB_OFFLINE"] = previous_hub
        if previous_transformers is None:
            os.environ.pop("TRANSFORMERS_OFFLINE", None)
        else:
            os.environ["TRANSFORMERS_OFFLINE"] = previous_transformers


def _revision_directory(model_dir: pathlib.Path, revision: str) -> pathlib.Path:
    """Return a commit directory after validating the model root and commit ID."""
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError("upstream returned an invalid model revision")
    if model_dir.is_symlink() or not model_dir.is_dir():
        raise ValueError("model directory must be a real mounted directory")
    versions = model_dir / ".versions"
    if versions.is_symlink():
        raise ValueError("model versions directory must not be a symbolic link")
    versions.mkdir(mode=0o770, exist_ok=True)
    if versions.stat().st_uid != os.getuid() and not os.access(versions, os.W_OK):
        raise PermissionError("model versions directory is not writable by this service")
    return versions / revision


def _verify_download(directory: pathlib.Path, installer) -> dict[str, str]:
    """Accept only regular allowlisted files within bounded sizes and record hashes."""
    expected = set(installer.FILES)
    actual = set()
    manifest: dict[str, str] = {}
    for path in directory.rglob("*"):
        relative = path.relative_to(directory).as_posix()
        if relative.startswith(".cache/huggingface/") or relative in {
            ".lite-nas-revision",
            ".lite-nas-sha256",
        }:
            continue
        if path.is_symlink():
            raise ValueError(f"upstream model contains a symbolic link: {relative}")
        if path.is_dir():
            continue
        if not path.is_file() or relative not in expected:
            raise ValueError(f"upstream model contains an unexpected file: {relative}")
        size = path.stat().st_size
        if relative.endswith(".onnx_data"):
            limit = 300 * 1024 * 1024
        elif relative.endswith(".onnx"):
            limit = MAX_MODEL_FILE_BYTES
        else:
            limit = 25 * 1024 * 1024
        if size <= 0 or size > limit:
            raise ValueError(f"upstream model file has an invalid size: {relative}")
        with path.open("rb") as handle:
            digest = hashlib.file_digest(handle, "sha256").hexdigest()
        manifest[relative] = digest
        actual.add(relative)
    if actual != expected:
        missing = sorted(expected - actual)
        raise ValueError(f"upstream model is missing expected files: {', '.join(missing)}")
    return manifest


def _smoke_test(model: str, model_dir: pathlib.Path) -> tuple:
    """Create an ONNX Runtime session and verify embeddings from the candidate files."""
    import base64
    import math
    import struct

    loaded = embed_text.load_model(model, model_dir)
    encoded = embed_text.embed(SMOKE_TEXTS[model], model, loaded)
    expected_size = 384 if model == "e5" else 768
    if len(encoded) != 3:
        raise ValueError("candidate model returned an invalid number of vectors")
    for vector in encoded:
        raw = base64.b64decode(vector, validate=True)
        if len(raw) != expected_size * 4:
            raise ValueError("candidate model returned an incompatible vector size")
        values = struct.unpack(f"<{expected_size}f", raw)
        norm = math.sqrt(sum(value * value for value in values))
        if not math.isfinite(norm) or abs(norm - 1.0) >= 1e-3:
            raise ValueError("candidate model returned an invalid normalized vector")
    return loaded


def _activate(model_dir: pathlib.Path, revision: str) -> None:
    """Atomically point the stable model path at a validated immutable revision."""
    active = model_dir / "active"
    if active.exists() and not active.is_symlink():
        raise ValueError("active model path is not a managed symbolic link")
    temporary = model_dir / f".active-{uuid.uuid4().hex}"
    os.symlink(f".versions/{revision}", temporary)
    os.replace(temporary, active)


def _remove_legacy_files(model_dir: pathlib.Path) -> None:
    """Remove pre-versioned model files without following any symbolic links."""
    reserved = {"active", ".versions"}
    for path in model_dir.iterdir():
        if path.name in reserved:
            continue
        if path.is_symlink() or path.is_file():
            path.unlink()
        elif path.is_dir():
            shutil.rmtree(path)


def prepare_upgrade(model: str, model_dir: pathlib.Path | None = None) -> tuple[tuple | None, str]:
    """Download the latest public revision and validate it without changing the active model."""
    if model not in UPSTREAM_MODELS:
        raise ValueError("only supported ONNX embedding models can be upgraded")
    installer = UPSTREAM_MODELS[model]
    directory = model_dir or embed_text.MODEL_ROOT / (
        "e5-model" if model == "e5" else "embeddinggemma-model"
    )
    versions = directory / ".versions"
    current = embed_text.model_directory(model, directory)
    current_revision = ""
    marker = current / ".lite-nas-revision"
    if marker.is_file() and not marker.is_symlink() and marker.stat().st_size <= 64:
        current_revision = marker.read_text(encoding="utf-8").strip()

    from huggingface_hub import HfApi, snapshot_download

    repo_id = installer.MODEL_ID
    with _enable_model_downloads():
        revision = HfApi().model_info(repo_id=repo_id, revision="main", token=False).sha
    if not isinstance(revision, str) or not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError("upstream did not provide a valid immutable model revision")
    if revision == current_revision:
        return None, revision

    target = _revision_directory(directory, revision)
    if target.is_symlink():
        raise ValueError("upstream revision target must not be a symbolic link")
    if not target.exists():
        staging = versions / f".staging-{uuid.uuid4().hex}"
        staging.mkdir(mode=0o770)
        try:
            with _enable_model_downloads():
                snapshot_download(
                    repo_id=repo_id,
                    revision=revision,
                    local_dir=staging,
                    allow_patterns=installer.FILES,
                    max_workers=2,
                    token=False,
                )
            manifest = _verify_download(staging, installer)
            (staging / ".lite-nas-revision").write_text(revision + "\n", encoding="utf-8")
            manifest_text = (
                "\n".join(f"{name} {manifest[name]}" for name in sorted(manifest)) + "\n"
            )
            (staging / ".lite-nas-sha256").write_text(manifest_text, encoding="utf-8")
            _smoke_test(model, staging)
            staging.rename(target)
        except Exception:
            if staging.exists():
                shutil.rmtree(staging)
            raise
    manifest = _verify_download(target, installer)
    manifest_path = target / ".lite-nas-sha256"
    if manifest_path.is_symlink() or not manifest_path.is_file():
        raise ValueError("stored upstream revision has no integrity manifest")
    if manifest_path.stat().st_size > 4096:
        raise ValueError("stored upstream revision manifest is too large")
    expected_manifest = "\n".join(f"{name} {manifest[name]}" for name in sorted(manifest)) + "\n"
    if manifest_path.read_text(encoding="utf-8") != expected_manifest:
        raise ValueError("stored upstream revision integrity check failed")
    marker = target / ".lite-nas-revision"
    if (
        not marker.is_file()
        or marker.is_symlink()
        or marker.read_text(encoding="utf-8").strip() != revision
    ):
        raise ValueError("stored upstream revision marker does not match its commit")
    return _smoke_test(model, target), revision


def activate_upgrade(model: str, revision: str, model_dir: pathlib.Path | None = None) -> str:
    """Atomically activate a previously validated immutable ONNX revision."""
    if model not in UPSTREAM_MODELS:
        raise ValueError("only supported ONNX embedding models can be upgraded")
    directory = model_dir or embed_text.MODEL_ROOT / (
        "e5-model" if model == "e5" else "embeddinggemma-model"
    )
    target = _revision_directory(directory, revision)
    _activate(directory, revision)
    try:
        _remove_legacy_files(directory)
        versions = directory / ".versions"
        for previous in versions.iterdir():
            if previous == target:
                continue
            if previous.is_symlink() or previous.is_file():
                previous.unlink()
            elif previous.is_dir():
                shutil.rmtree(previous)
    except OSError:
        # Keep the active model successful even if obsolete data cannot be pruned.
        pass
    return revision


def upgrade(model: str, model_dir: pathlib.Path | None = None) -> tuple[tuple, str]:
    """Fetch, validate, and activate the newest compatible ONNX revision."""
    candidate, revision = prepare_upgrade(model, model_dir)
    if candidate is None:
        return embed_text.load_model(model, model_dir), revision
    activate_upgrade(model, revision, model_dir)
    return candidate, revision
