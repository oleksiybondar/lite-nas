"""Detect the source language and translate short Moments metadata with local OPUS models."""

from pathlib import Path
from functools import lru_cache

LANGUAGES = {"en", "uk", "da"}
MODEL_ROOT = Path("/usr/local/lib/lite-nas/moments/opus-model")
MODEL_ID = "Helsinki-NLP/opus-mt"


@lru_cache(maxsize=2)
def load_pair(source: str, target: str):
    """Reuse bounded in-memory OPUS weights for repeated metadata requests."""
    from transformers import MarianMTModel, MarianTokenizer

    directory = MODEL_ROOT / f"{source}-{target}"
    tokenizer = MarianTokenizer.from_pretrained(directory, local_files_only=True)
    model = MarianMTModel.from_pretrained(directory, local_files_only=True)
    model.eval()
    return tokenizer, model


def detect_language(text: str) -> str:
    """Return one supported language for a bounded nonempty text."""
    import langid

    if not isinstance(text, str) or not text.strip() or len(text) > 4000:
        raise ValueError("text must contain 1 to 4000 characters")
    langid.set_languages(["en", "uk", "da"])
    language, _ = langid.classify(text)
    if language not in LANGUAGES:
        raise ValueError("language is not supported")
    return language


def translate(text: str, source: str, target: str) -> str:
    """Translate through locally installed pair weights without network access."""
    if source not in LANGUAGES or target not in LANGUAGES:
        raise ValueError("unsupported language")
    if not isinstance(text, str) or not text.strip() or len(text) > 4000:
        raise ValueError("text must contain 1 to 4000 characters")
    if source == target:
        return text
    if source != "en" and target != "en":
        return translate(translate(text, source, "en"), "en", target)
    import torch

    tokenizer, model = load_pair(source, target)
    encoded = tokenizer(text, return_tensors="pt", truncation=True, max_length=512)
    with torch.inference_mode():
        generated = model.generate(**encoded, max_new_tokens=512)
    return tokenizer.batch_decode(generated, skip_special_tokens=True)[0].strip()
