"""Install the four pinned OPUS direction models into one host model directory."""

import pathlib
import sys

from huggingface_hub import snapshot_download

REVISIONS = {
    "en-uk": "634fdc4",
    "uk-en": "1b9a2a0",
    "en-da": "55d88cd",
    "da-en": "0960cff",
}
FILES = [
    "config.json",
    "generation_config.json",
    "pytorch_model.bin",
    "source.spm",
    "target.spm",
    "tokenizer_config.json",
    "vocab.json",
]


def main() -> None:
    """Download only runtime files and retain completed models on later deployments."""
    if len(sys.argv) != 2:
        raise SystemExit("usage: install_translation_models.py ABSOLUTE_MODEL_DIR")
    root = pathlib.Path(sys.argv[1])
    if not root.is_absolute() or ".." in root.parts or root.is_symlink():
        raise SystemExit("model directory must be clean and absolute")
    for pair, revision in REVISIONS.items():
        directory = root / pair
        marker = directory / ".lite-nas-revision"
        if marker.is_file() and marker.read_text().strip() == revision and all(
            (directory / name).is_file() for name in FILES
        ):
            continue
        directory.mkdir(parents=True, exist_ok=True)
        snapshot_download(
            repo_id=f"Helsinki-NLP/opus-mt-{pair}",
            revision=revision,
            local_dir=directory,
            allow_patterns=FILES,
            max_workers=2,
        )
        if not all((directory / name).is_file() for name in FILES):
            raise RuntimeError(f"incomplete OPUS model: {pair}")
        marker.write_text(revision + "\n")


if __name__ == "__main__":
    main()
