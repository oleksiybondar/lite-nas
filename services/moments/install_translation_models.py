"""Install and verify the four pinned Xenova OPUS ONNX exports."""

import hashlib
import pathlib
import sys

from huggingface_hub import snapshot_download

REVISIONS = {
    "en-uk": "e6ca587292984b343fd829b6430ed55858496525",
    "uk-en": "b2ad6afa424aaeff8913ff350860b7a7b7c0a607",
    "en-da": "33862dc071a5cc43e821e60742553c501c587e77",
    "da-en": "6496d5e47a016552357be8f06294096609256ac4",
}
FILES = (
    "config.json", "tokenizer_config.json", "source.spm", "target.spm", "vocab.json",
    "onnx/encoder_model_quantized.onnx", "onnx/decoder_model_quantized.onnx",
)
HASHES = {
    "en-uk": (
        "ebc0566353109870e23f338060577d54803ca5d6eb97f1752d53f7402ab92dfb",
        "99508ffbf78bddc5d872e78d93de3905e133c6a68a923730b9402a0ec28ce0c9",
        "4dc9157e60a15b157c2f3d5f892379b03aed111c9fe8ac7cecba5f2aa56379ef",
        "7abd810b2df512e6fe177f8732f6a0b3107614c84cc52aba20d805b4cb0d7b6b",
        "e8b45188b1db6a4e0f960813e1bd493948ab0bc4d57b069ea03e77a78b7567d4",
        "234c3738c258b3b7c913452a4ab6203b1a24f459355af8ef563dd4d94792d087",
        "60881867e00ee1c5ef5fb79cde3a52e5d76437199731cd6896b1cd948bb3ea29",
    ),
    "uk-en": (
        "40aceb41a0b2d5822100b08cf6b80f13a246e1104ec4bdf0904d62661b75063a",
        "00457d284068498f364aae9ad88ea377f3fc28cb11a27f5847af56704b88df81",
        "7abd810b2df512e6fe177f8732f6a0b3107614c84cc52aba20d805b4cb0d7b6b",
        "4dc9157e60a15b157c2f3d5f892379b03aed111c9fe8ac7cecba5f2aa56379ef",
        "e8b45188b1db6a4e0f960813e1bd493948ab0bc4d57b069ea03e77a78b7567d4",
        "5e8c4c7e88742efa0a8e013f3897f17e29357d54b8c86a13472669546d6ed561",
        "83b44c8e29a1667c010f9ce6a261c060f03d55f25b57715be7e148a090d8674e",
    ),
    "en-da": (
        "9c4c6652a8bfd906673b85194060e4fc13bb5521f7357f3cb573c6d6c37c7947",
        "c9ca1193cf4670a444db7b9783fce94a74c3cd959b1139e550c51a962bfaf069",
        "08d1d21ea3f6f80f06484db753c1a60238b2acfe4aa0fafd496be869857f697f",
        "c97d12d35fe411947392d927f0be14985e2ea0e5cf258164db7f37780563ca15",
        "c329aacdc29f1f83df0a4d32ded5858405cccb3ff45558fb2dd0f07d04ad558b",
        "0b607addd3d4eb4ab6560cbcdac6f0018bf90b52eee2069412ba9f4a2e00f2f6",
        "1a6f5af760f33efd9038bcb805165bf18945cc5eaa547cc69f80d94e627ff282",
    ),
    "da-en": (
        "ae9bd343d197231b82cb92382199f820665e75d0d26ee9b51c9881782d4e3640",
        "668fdf7acfb1aa3275712cdb41bdfec30f04c4def4281e5466c20d5a6b5762b6",
        "c97d12d35fe411947392d927f0be14985e2ea0e5cf258164db7f37780563ca15",
        "08d1d21ea3f6f80f06484db753c1a60238b2acfe4aa0fafd496be869857f697f",
        "c329aacdc29f1f83df0a4d32ded5858405cccb3ff45558fb2dd0f07d04ad558b",
        "0c4522c24f540c82a3e5ae58a079a9919448adf23798142a1821f189646715d7",
        "feae6f1b8b5c7219d40338e618537505f1c842f7f122f24aa3dbb49691b8e7af",
    ),
}


def valid_model(directory: pathlib.Path, pair: str) -> bool:
    """Verify the revision and each regular runtime file before reuse."""
    marker = directory / ".lite-nas-revision"
    if directory.is_symlink() or marker.is_symlink() or not marker.is_file():
        return False
    if marker.stat().st_size > 64 or marker.read_text().strip() != REVISIONS[pair]:
        return False
    for name, digest in zip(FILES, HASHES[pair], strict=True):
        path = directory / name
        if path.is_symlink() or path.parent.is_symlink() or not path.is_file():
            return False
        if path.stat().st_size > 200 * 1024 * 1024:
            return False
        with path.open("rb") as handle:
            if hashlib.file_digest(handle, "sha256").hexdigest() != digest:
                return False
    return True


def main() -> None:
    """Download only pinned artifacts and publish their marker after verification."""
    if len(sys.argv) != 2:
        raise SystemExit("usage: install_translation_models.py ABSOLUTE_MODEL_DIR")
    root = pathlib.Path(sys.argv[1])
    if not root.is_absolute() or ".." in root.parts or root.is_symlink():
        raise SystemExit("model directory must be clean and absolute")
    for pair, revision in REVISIONS.items():
        directory = root / pair
        if valid_model(directory, pair):
            continue
        if directory.is_symlink() or (directory / "onnx").is_symlink():
            raise RuntimeError("model directory contains a symbolic link")
        directory.mkdir(parents=True, exist_ok=True)
        marker = directory / ".lite-nas-revision"
        marker.unlink(missing_ok=True)
        snapshot_download(
            repo_id=f"Xenova/opus-mt-{pair}", revision=revision,
            local_dir=directory, allow_patterns=FILES, max_workers=2,
        )
        marker.write_text(revision + "\n")
        if not valid_model(directory, pair):
            marker.unlink(missing_ok=True)
            raise RuntimeError(f"OPUS ONNX files do not match pinned revision: {pair}")


if __name__ == "__main__":
    main()
