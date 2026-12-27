"""Validate the typed input passed to local Moments model processes."""

import json
import unicodedata


def safe_ai_encoding(value: str) -> bool:
    """Allow ordinary prose whitespace and valid Unicode scalar values."""
    return isinstance(value, str) and all(
        char in "\t\r\n" or unicodedata.category(char) not in {"Cc", "Cs"}
        for char in value
    )


def valid_ai_text(value: str, max_bytes: int, max_characters: int) -> bool:
    """Bound plaintext before tokenization and reject malformed input."""
    return (
        isinstance(value, str)
        and 0 < len(value) <= max_characters
        and bool(value.strip())
        and safe_ai_encoding(value)
        and len(value.encode("utf-8")) <= max_bytes
    )


def unique_object(items: list[tuple]) -> dict:
    """Reject ambiguous JSON fields before an operation can consume them."""
    result = {}
    for key, value in items:
        if key in result:
            raise ValueError("duplicate model request field")
        result[key] = value
    return result


def decode_model_input(payload: bytes, max_bytes: int) -> dict:
    """Decode a bounded UTF-8 object with unique field names."""
    if len(payload) > max_bytes:
        raise ValueError("model request is too large")
    try:
        result = json.loads(payload.decode("utf-8"), object_pairs_hook=unique_object)
    except RecursionError as error:
        raise ValueError("model request is nested too deeply") from error
    if not isinstance(result, dict):
        raise ValueError("invalid model request fields")
    return result
