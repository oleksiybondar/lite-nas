"""Check real local vector inference before enabling a downloaded model."""

import base64
import math
import os
import struct
import sys

import embed_text


def main() -> None:
    """Load one selected model and verify normalized semantic output."""
    if len(sys.argv) != 2 or sys.argv[1] not in ("e5", "embeddinggemma"):
        raise SystemExit("usage: smoke_embedding_model.py e5|embeddinggemma")
    model = sys.argv[1]
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    if model == "e5":
        texts = [
            "query: маленька дівчинка і квіти",
            "passage: a little girl holding flowers",
            "passage: a mountain road",
        ]
        expected_size = 384
    else:
        texts = [
            "task: search result | query: маленька дівчинка і квіти",
            "title: none | text: a little girl holding flowers",
            "title: none | text: a mountain road",
        ]
        expected_size = 768
    encoded = embed_text.embed(texts, model)
    vectors = []
    for item in encoded:
        raw = base64.b64decode(item, validate=True)
        vector = struct.unpack(f"<{len(raw) // 4}f", raw)
        if len(vector) != expected_size or abs(math.sqrt(sum(value * value for value in vector)) - 1.0) >= 1e-3:
            raise RuntimeError("embedding model returned an invalid normalized vector")
        vectors.append(vector)
    if sum(left * right for left, right in zip(vectors[0], vectors[1])) <= sum(
        left * right for left, right in zip(vectors[0], vectors[2])
    ):
        raise RuntimeError("embedding model semantic smoke check failed")


if __name__ == "__main__":
    main()
