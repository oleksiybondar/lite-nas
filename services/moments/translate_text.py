"""Translate Moments metadata using pinned local OPUS ONNX graphs."""

import json
from pathlib import Path

from model_runtime import release_memory

LANGUAGES = {"en", "uk", "da"}
MODEL_ROOT = Path("/usr/local/lib/lite-nas/moments/opus-onnx-model")
MODEL_ID = "Helsinki-NLP/opus-mt"
DIRECTION_PAIRS = ("en-uk", "uk-en", "en-da", "da-en")


def load_model() -> dict:
    """Create an empty cache; direction sessions and the detector load on first use."""
    return {}


def detect_language(text: str, loaded: dict | None = None) -> str:
    """Detect supported text, caching the classifier only in its owning runtime."""

    if not isinstance(text, str) or not text.strip() or len(text) > 4000:
        raise ValueError("text must contain 1 to 4000 characters")
    from langid.langid import LanguageIdentifier, model

    cache = loaded if loaded is not None else load_model()
    if "identifier" not in cache:
        identifier = LanguageIdentifier.from_modelstring(model)
        identifier.set_languages(["en", "uk", "da"])
        cache["identifier"] = identifier
    language, _ = cache["identifier"].classify(text)
    if language not in LANGUAGES:
        raise ValueError("language is not supported")
    return language


def translate(text: str, source: str, target: str, loaded: dict | None = None) -> str:
    """Reuse lazily loaded local direction sessions, pivoting through English."""
    if source not in LANGUAGES or target not in LANGUAGES:
        raise ValueError("unsupported language")
    if not isinstance(text, str) or not text.strip() or len(text) > 4000:
        raise ValueError("text must contain 1 to 4000 characters")
    if source == target:
        return text
    cache = loaded if loaded is not None else load_model()
    if source != "en" and target != "en":
        return translate(translate(text, source, "en", cache), "en", target, cache)
    import numpy as np

    pair = f"{source}-{target}"
    tokenizer, config, encoder, decoder = _cached_direction(pair, cache)
    encoded = tokenizer(text, return_tensors="np", truncation=True, max_length=512)
    hidden = encoder.run(None, dict(encoded))[0]
    tokens = [config["decoder_start_token_id"]]
    for _ in range(512):
        logits = decoder.run(["logits"], {
            "encoder_attention_mask": encoded["attention_mask"],
            "input_ids": np.asarray([tokens], dtype=np.int64),
            "encoder_hidden_states": hidden,
        })[0]
        logits[0, -1, config["pad_token_id"]] = -np.inf
        token = int(np.argmax(logits[0, -1]))
        if token == config["eos_token_id"]:
            break
        tokens.append(token)
    else:
        raise RuntimeError("translation exceeded model output limit")
    result = tokenizer.decode(tokens[1:], skip_special_tokens=True).strip()
    if not result:
        raise RuntimeError("translation model returned empty text")
    return result


def _cached_direction(pair: str, cache: dict):
    """Keep only the active OPUS direction's native sessions in the runtime cache."""
    if pair not in cache:
        evicted = False
        for loaded_pair in DIRECTION_PAIRS:
            if loaded_pair in cache:
                del cache[loaded_pair]
                evicted = True
        if evicted:
            release_memory()
        cache[pair] = load_direction(pair)
    return cache[pair]


def load_direction(pair: str):
    """Load one validated OPUS direction's tokenizer and both CPU ONNX sessions."""
    if pair not in DIRECTION_PAIRS:
        raise ValueError("unsupported translation direction")
    from transformers import MarianTokenizer
    import onnxruntime as ort

    directory = MODEL_ROOT / pair
    tokenizer = MarianTokenizer.from_pretrained(directory, local_files_only=True)
    with (directory / "config.json").open(encoding="utf-8") as config_file:
        config = json.load(config_file)
    options = ort.SessionOptions()
    options.intra_op_num_threads = 1
    options.inter_op_num_threads = 1
    options.graph_optimization_level = ort.GraphOptimizationLevel.ORT_DISABLE_ALL
    options.enable_cpu_mem_arena = False
    options.enable_mem_pattern = False
    encoder = ort.InferenceSession(
        str(directory / "onnx/encoder_model_quantized.onnx"),
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    decoder = ort.InferenceSession(
        str(directory / "onnx/decoder_model_quantized.onnx"),
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    return tokenizer, config, encoder, decoder
