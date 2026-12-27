"""Bounded offline SmolVLM caption inference using ONNX Runtime."""

import base64
import binascii
import io
import json
import os
import sys

from ai_input import decode_model_input

os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
import warnings

MAX_IMAGE_PIXELS = 100_000_000
MAX_IMAGE_BYTES = 100 * 1024 * 1024
MAX_REQUEST_BYTES = 4 * ((MAX_IMAGE_BYTES + 2) // 3) + 1024
SUPPORTED_FORMATS = ("JPEG", "PNG", "WEBP", "GIF", "BMP", "TIFF")
MODEL_DIR = "/usr/local/lib/lite-nas/moments/smolvlm-model"
IMAGE_TOKEN_ID = 49190
IMAGE_TOKEN_COUNT = 64
EOS_TOKENS = {2, 49279}
PROMPT = (
    "<|im_start|>User:<fake_token_around_image><global-img>"
    + "<image>" * IMAGE_TOKEN_COUNT
    + "<fake_token_around_image>Describe this image in one short sentence."
    + "<end_of_utterance>\nAssistant:"
)


def decode_image(encoded: str):
    """Decode one bounded still image for local caption inference."""
    from PIL import Image

    Image.MAX_IMAGE_PIXELS = MAX_IMAGE_PIXELS
    warnings.simplefilter("error", Image.DecompressionBombWarning)
    if not isinstance(encoded, str) or len(encoded) > MAX_REQUEST_BYTES:
        raise ValueError("invalid image input")
    data = base64.b64decode(encoded, validate=True)
    return decode_image_bytes(data)


def decode_image_bytes(data: bytes):
    """Decode one already-reassembled bounded source image for inference."""
    with io.BytesIO(data) as buffer:
        return decode_image_buffer(buffer)


def decode_image_buffer(buffer: io.BytesIO):
    """Decode from the caller-owned buffer without copying the encoded image."""
    from PIL import Image

    Image.MAX_IMAGE_PIXELS = MAX_IMAGE_PIXELS
    warnings.simplefilter("error", Image.DecompressionBombWarning)
    if not 1 <= buffer.seek(0, io.SEEK_END) <= MAX_IMAGE_BYTES:
        raise ValueError("image exceeds byte limit")
    buffer.seek(0)
    with Image.open(buffer, formats=SUPPORTED_FORMATS) as source:
        if source.width * source.height > MAX_IMAGE_PIXELS:
            raise ValueError("image exceeds pixel limit")
        source.thumbnail((1024, 1024))
        return source.convert("RGB")


def load_model(model_dir: str = MODEL_DIR):
    """Load the tokenizer and pinned CPU-compatible ONNX graphs once."""
    from transformers import AutoTokenizer
    import onnxruntime as ort

    tokenizer = AutoTokenizer.from_pretrained(model_dir, local_files_only=True)
    options = ort.SessionOptions()
    options.intra_op_num_threads = 2
    options.inter_op_num_threads = 1
    options.add_session_config_entry("session.intra_op.allow_spinning", "0")
    sessions = tuple(
        ort.InferenceSession(
            os.path.join(model_dir, "onnx", filename),
            providers=["CPUExecutionProvider"],
            sess_options=options,
        )
        for filename in (
            "embed_tokens_int8.onnx",
            "vision_encoder_quantized.onnx",
            "decoder_model_merged_int8.onnx",
        )
    )
    return tokenizer, sessions


def caption(image, loaded) -> str:
    """Generate an English caption for one image using one global image patch."""
    import numpy as np
    from PIL import Image

    tokenizer, (embedding, vision, decoder) = loaded
    resized = image.resize((512, 512), Image.Resampling.BILINEAR)
    pixels = (np.asarray(resized, dtype=np.float32) / 127.5 - 1).transpose(2, 0, 1)
    features = vision.run(None, {
        "pixel_values": pixels[None, None],
        "pixel_attention_mask": np.ones((1, 1, 512, 512), dtype=np.bool_),
    })[0]
    ids = np.asarray([tokenizer.encode(PROMPT, add_special_tokens=False)], dtype=np.int64)
    embedded = embedding.run(None, {"input_ids": ids})[0]
    if np.count_nonzero(ids == IMAGE_TOKEN_ID) != IMAGE_TOKEN_COUNT or features.shape != (1, 64, 576):
        raise ValueError("invalid caption model image features")
    embedded[ids == IMAGE_TOKEN_ID] = features.reshape(-1, 576)
    cache = {
        f"past_key_values.{layer}.{kind}": np.empty((1, 3, 0, 64), dtype=np.float32)
        for layer in range(30)
        for kind in ("key", "value")
    }
    generated = []
    for _ in range(40):
        length = cache["past_key_values.0.key"].shape[2]
        count = embedded.shape[1]
        outputs = decoder.run(None, {
            "inputs_embeds": embedded,
            "attention_mask": np.ones((1, length + count), dtype=np.int64),
            "position_ids": np.arange(length, length + count, dtype=np.int64)[None, :],
            **cache,
        })
        token = int(np.argmax(outputs[0][0, -1]))
        if token in EOS_TOKENS:
            break
        generated.append(token)
        cache = {
            item.name.replace("present.", "past_key_values.", 1): value
            for item, value in zip(decoder.get_outputs()[1:], outputs[1:])
        }
        embedded = embedding.run(None, {"input_ids": np.array([[token]], dtype=np.int64)})[0]
    result = tokenizer.decode(generated, skip_special_tokens=True).strip()
    if not result:
        raise ValueError("caption model returned empty text")
    return result


def main() -> None:
    """Load local model weights once and caption newline-delimited image requests."""
    try:
        from PIL import Image
        loaded = load_model(os.environ.get("LITE_NAS_CAPTION_MODEL_DIR", MODEL_DIR))
    except Exception as error:
        print(f"caption startup failed: {type(error).__name__}: {error}", file=sys.stderr)
        print('{"ready":false}', flush=True)
        raise SystemExit(1) from error

    print('{"ready":true}', flush=True)
    while line := sys.stdin.buffer.readline(MAX_REQUEST_BYTES + 1):
        if len(line) > MAX_REQUEST_BYTES or not line.endswith(b"\n"):
            print('{"caption":""}', flush=True)
            return
        try:
            request = decode_model_input(line, MAX_REQUEST_BYTES)
            if set(request) != {"image"}:
                raise ValueError("invalid caption request fields")
            image = decode_image(request["image"])
            result = caption(image, loaded)
            print(json.dumps({"caption": result}), flush=True)
        except (
            KeyError,
            ValueError,
            OSError,
            TypeError,
            binascii.Error,
            Image.DecompressionBombWarning,
            Image.DecompressionBombError,
        ) as error:
            print(f"caption request failed: {type(error).__name__}", file=sys.stderr)
            print('{"caption":""}', flush=True)


if __name__ == "__main__":
    main()
