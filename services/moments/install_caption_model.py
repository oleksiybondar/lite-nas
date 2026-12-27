"""Install and verify the original SmolVLM ONNX caption graphs."""

import hashlib
import pathlib
import sys

from huggingface_hub import snapshot_download

MODEL_ID = "HuggingFaceTB/SmolVLM-256M-Instruct"
MODEL_REVISION = "d039ab0d4b9311b617e8ffec1d06c8464364aeb3"
FILE_SHA256 = {
    "config.json": "b70fb4bfde88df9eeebc9d8ff523733b8bf70d6c9b06c610325960e06ae9db52",
    "processor_config.json": "e7bff42da73ae9eec9042ef20e066e11f1ee20f025358ff79131e3c0fb549b46",
    "preprocessor_config.json": "6cb6e36d6fcb88ca1502c4a26750715dc3e7dedddc9a8f17b27d8d167d1457e7",
    "tokenizer.json": "5ece781dc8d2b2f3e2f289ca0ae50b17cfc27dd27bfe7971bb8241e0b964331a",
    "tokenizer_config.json": "8a68fb58021bc3df79d70f3d5fa79d2e709083872be1f6965cc9bcd12f3ba66a",
    "special_tokens_map.json": "aa0ff906077086dfa9734a7f97f68c825877a48f9468807be65504495cdeef09",
    "generation_config.json": "067a2a54e5f87162ecac6e0e911cc4665fc8f7f3324794ecbac0f76badb56636",
    "onnx/decoder_model_merged_int8.onnx": "306fad6cec3b5b7613600b74abf1e410fa50000fbc81292c0d083bd8d85b5fe2",
    "onnx/embed_tokens_int8.onnx": "4b919b829fe2bf225e42431230c56891116f0149e5170e36c99bcc0cfae0d2ef",
    "onnx/vision_encoder_quantized.onnx": "f82adc84246fbfe8651038470166385452682cc889538f5106544e622e5f1595",
}


def valid_model(directory: pathlib.Path) -> bool:
    """Accept only the pinned revision and exact, regular runtime files."""
    marker = directory / ".lite-nas-revision"
    if directory.is_symlink() or marker.is_symlink() or not marker.is_file():
        return False
    if marker.stat().st_size > 64 or marker.read_text().strip() != MODEL_REVISION:
        return False
    for name, expected in FILE_SHA256.items():
        path = directory / name
        if path.is_symlink() or not path.is_file() or path.parent.is_symlink():
            return False
        if path.stat().st_size > (200 * 1024 * 1024 if name.endswith(".onnx") else 25 * 1024 * 1024):
            return False
        with path.open("rb") as handle:
            if hashlib.file_digest(handle, "sha256").hexdigest() != expected:
                return False
    return True


def main() -> None:
    """Reuse a verified model or download and verify all pinned runtime files."""
    if len(sys.argv) != 2:
        raise SystemExit("usage: install_caption_model.py ABSOLUTE_MODEL_DIR")
    directory = pathlib.Path(sys.argv[1])
    if not directory.is_absolute() or ".." in directory.parts or directory.is_symlink():
        raise SystemExit("model directory must be clean and absolute")
    if valid_model(directory):
        return
    directory.mkdir(parents=True, exist_ok=True)
    if (directory / "onnx").is_symlink():
        raise RuntimeError("model directory contains a symbolic link")
    marker = directory / ".lite-nas-revision"
    marker.unlink(missing_ok=True)
    snapshot_download(
        repo_id=MODEL_ID,
        revision=MODEL_REVISION,
        local_dir=directory,
        allow_patterns=list(FILE_SHA256),
        max_workers=2,
    )
    marker.write_text(MODEL_REVISION + "\n")
    if not valid_model(directory):
        marker.unlink(missing_ok=True)
        raise RuntimeError("SmolVLM files do not match the pinned revision")


if __name__ == "__main__":
    main()
