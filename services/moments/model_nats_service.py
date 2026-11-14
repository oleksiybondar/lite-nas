"""Serve Moments model inference over bounded NATS request/reply subjects."""

import asyncio
import base64
import configparser
import json
import os
import pathlib
import signal
import ssl
import sys
import time
import uuid

import nats

MAX_CHUNK_BYTES = 8 * 1024 * 1024
MAX_IMAGE_BYTES = 64 * 1024 * 1024
MAX_TEXT_REQUEST_BYTES = 4 * 1024 * 1024
CAPTION_SUBJECT = "moments.captions.rpc"
VECTOR_SUBJECT = "moments.vectors.rpc"
CONFIG_PATH = "/etc/lite-nas/moments.conf"


def read_config() -> configparser.ConfigParser:
    """Read the shared Moments config once and fail closed when it is unavailable."""
    config = configparser.ConfigParser(interpolation=None)
    if not config.read(os.environ.get("LITE_NAS_CONFIG", CONFIG_PATH)):
        raise RuntimeError("Moments config file is unavailable")
    return config


def read_messaging_config(service: str) -> tuple[str, ssl.SSLContext]:
    """Load the selected model service's TLS NATS credentials from shared config."""
    config = read_config()
    section = config[f"{service}_messaging"]
    context = ssl.create_default_context(cafile=section["ca"])
    context.load_cert_chain(section["cert"], section["key"])
    return section["url"], context


def decode_chunk(request: dict) -> tuple[str, int, bytes]:
    """Validate one image chunk before retaining its bytes in the bounded upload."""
    upload_id = request.get("upload_id")
    sequence = request.get("sequence")
    encoded = request.get("data")
    if not isinstance(upload_id, str) or len(upload_id) != 36:
        raise ValueError("invalid upload id")
    if not isinstance(sequence, int) or isinstance(sequence, bool) or sequence < 0:
        raise ValueError("invalid chunk sequence")
    if not isinstance(encoded, str) or len(encoded) > MAX_CHUNK_BYTES * 4 // 3 + 8:
        raise ValueError("invalid image chunk")
    data = base64.b64decode(encoded, validate=True)
    if not data or len(data) > MAX_CHUNK_BYTES:
        raise ValueError("invalid image chunk size")
    return upload_id, sequence, data


async def caption_service() -> None:
    """Load BLIP once, buffer one bounded chunked image, and serve caption RPC."""
    import caption_image

    model_dir = os.environ.get("LITE_NAS_BLIP_MODEL_DIR", "/models/blip-model")
    configured = bool(read_config()["storage"].get("caption_script", ""))

    def load_model():
        """Load the pinned local caption weights without network access."""
        from transformers import BlipForConditionalGeneration, BlipProcessor

        loaded_processor = BlipProcessor.from_pretrained(model_dir, local_files_only=True)
        loaded_model = BlipForConditionalGeneration.from_pretrained(
            model_dir, local_files_only=True, use_safetensors=True
        )
        loaded_model.eval()
        return loaded_processor, loaded_model

    processor, model = load_model() if configured else (None, None)

    url, tls_context = read_messaging_config("captions")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)
    uploads: dict[str, dict] = {}

    async def handle(message) -> None:
        """Validate one RPC operation and answer its NATS reply inbox."""
        nonlocal processor, model
        try:
            request = json.loads(message.data)
            operation = message.subject.rsplit(".", 1)[-1]
            if operation == "begin":
                for stale_id, stale in list(uploads.items()):
                    if time.monotonic() - stale["created"] > 300:
                        del uploads[stale_id]
                size = request.get("size")
                if (
                    not isinstance(size, int)
                    or isinstance(size, bool)
                    or not 1 <= size <= MAX_IMAGE_BYTES
                ):
                    raise ValueError("invalid image size")
                if len(uploads) >= 1:
                    raise RuntimeError("caption upload capacity is full")
                upload_id = str(uuid.uuid4())
                uploads[upload_id] = {
                    "size": size,
                    "chunks": [],
                    "bytes": 0,
                    "created": time.monotonic(),
                }
                response = {"upload_id": upload_id, "chunk_bytes": MAX_CHUNK_BYTES}
            elif operation == "chunk":
                upload_id, sequence, data = decode_chunk(request)
                upload = uploads.get(upload_id)
                if upload is None or sequence != len(upload["chunks"]):
                    raise ValueError("unknown upload or out-of-order chunk")
                if upload["bytes"] + len(data) > upload["size"]:
                    raise ValueError("image upload exceeds declared size")
                upload["chunks"].append(data)
                upload["bytes"] += len(data)
                response = {"accepted": sequence}
            elif operation == "abort":
                uploads.pop(request.get("upload_id"), None)
                response = {"aborted": True}
            elif operation == "complete":
                if not configured or processor is None or model is None:
                    raise RuntimeError("caption model is disabled")
                upload_id = request.get("upload_id")
                upload = uploads.pop(upload_id, None)
                if upload is None or upload["bytes"] != upload["size"]:
                    raise ValueError("incomplete image upload")
                image = caption_image.decode_image_bytes(b"".join(upload["chunks"]))

                def infer_caption():
                    """Run synchronous CPU inference away from NATS's asyncio loop."""
                    inputs = processor(
                        images=image, text=caption_image.CAPTION_PREFIX, return_tensors="pt"
                    )
                    output = model.generate(**inputs, max_new_tokens=40)
                    return processor.decode(output[0], skip_special_tokens=True).strip()

                caption = await asyncio.to_thread(infer_caption)
                response = {"caption": caption}
            elif operation == "status":
                marker = os.path.join(model_dir, ".lite-nas-revision")
                version = (
                    pathlib.Path(marker).read_text(encoding="utf-8")[:64].strip()
                    if os.path.isfile(marker)
                    else ""
                )
                response = {
                    "ready": True,
                    "configured": configured,
                    "version": version,
                    "processes": 1,
                }
            elif operation == "reload":
                if not configured:
                    raise RuntimeError("caption model is disabled")
                processor, model = await asyncio.to_thread(load_model)
                response = {
                    "ready": True,
                    "configured": True,
                    "version": request.get("version", ""),
                    "processes": 1,
                }
            else:
                raise ValueError("unknown caption operation")
        except Exception as error:
            response = {"error": f"{type(error).__name__}: {error}", "_rpc_error": True}
        if message.reply:
            await message.respond(json.dumps(response, separators=(",", ":")).encode())

    await server.subscribe(f"{CAPTION_SUBJECT}.>", cb=handle)
    await server.flush()
    await run_until_signal(server)


async def vector_service() -> None:
    """Load the configured embedding model once and serve bounded vector RPC."""
    import embed_text

    config = read_config()
    model_name = config["storage"].get("embedding_model", "e5")
    if model_name not in ("e5", "embeddinggemma"):
        raise ValueError("invalid configured embedding model")
    configured = bool(config["storage"].get("embedding_script", ""))
    loaded = embed_text.load_model(model_name) if configured else None
    model_lock = asyncio.Lock()
    upgrade_lock = asyncio.Lock()
    upgrade_task: asyncio.Task | None = None
    upgrade_status = "idle"
    upgrade_error = ""
    url, tls_context = read_messaging_config("vectors")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)

    async def run_upgrade() -> None:
        """Fetch and validate outside the inference lock, then atomically activate."""
        nonlocal loaded, upgrade_status, upgrade_error
        try:
            async with upgrade_lock:
                from upgrade_embedding_model import activate_upgrade, prepare_upgrade

                candidate, version = await asyncio.to_thread(prepare_upgrade, model_name)
                if candidate is not None:
                    async with model_lock:
                        await asyncio.to_thread(activate_upgrade, model_name, version)
                        loaded = candidate
            upgrade_status = "idle"
        except Exception as error:
            upgrade_status = "failed"
            upgrade_error = f"{type(error).__name__}: {error}"[:512]

    async def handle(message) -> None:
        """Validate and answer a bounded text embedding request."""
        nonlocal loaded, upgrade_task, upgrade_status, upgrade_error
        try:
            operation = message.subject.rsplit(".", 1)[-1]
            if operation == "embed":
                if not configured or loaded is None:
                    raise RuntimeError("vector model is disabled")
                if len(message.data) > MAX_TEXT_REQUEST_BYTES:
                    raise ValueError("embedding request is too large")
                request = json.loads(message.data)
                texts = embed_text.validate_request(request, model_name)
                async with model_lock:
                    response = {
                        "vectors": await asyncio.to_thread(
                            embed_text.embed, texts, model_name, loaded
                        )
                    }
            elif operation == "status":
                model_root = pathlib.Path("/usr/local/lib/lite-nas/moments") / (
                    "embeddinggemma-model" if model_name == "embeddinggemma" else "e5-model"
                )
                active = embed_text.model_directory(model_name, model_root)
                marker = active / ".lite-nas-revision"
                version = (
                    marker.read_text(encoding="utf-8")[:64].strip() if marker.is_file() else ""
                )
                response = {
                    "ready": True,
                    "configured": configured,
                    "variant": model_name,
                    "version": version,
                    "processes": 1,
                    "upgrade_supported": configured,
                    "upgrade_status": upgrade_status,
                    "upgrade_error": upgrade_error,
                }
            elif operation == "reload":
                if not configured:
                    raise RuntimeError("vector model is disabled")
                async with model_lock:
                    loaded = await asyncio.to_thread(embed_text.load_model, model_name)
                    active = embed_text.model_directory(model_name)
                    marker = active / ".lite-nas-revision"
                    version = (
                        marker.read_text(encoding="utf-8")[:64].strip() if marker.is_file() else ""
                    )
                response = {
                    "ready": True,
                    "configured": True,
                    "variant": model_name,
                    "version": version,
                    "processes": 1,
                }
            elif operation == "upgrade":
                if not configured or loaded is None:
                    raise RuntimeError("vector model is disabled")
                if len(message.data) > 1024 or json.loads(message.data) != {}:
                    raise ValueError("model upgrade request must be an empty object")
                if upgrade_status != "upgrading":
                    upgrade_status = "upgrading"
                    upgrade_error = ""
                    upgrade_task = asyncio.create_task(run_upgrade())
                current_dir = embed_text.model_directory(model_name)
                current_marker = current_dir / ".lite-nas-revision"
                current_version = (
                    current_marker.read_text(encoding="utf-8")[:64].strip()
                    if current_marker.is_file()
                    else ""
                )
                response = {
                    "accepted": True,
                    "configured": True,
                    "variant": model_name,
                    "version": current_version,
                    "processes": 1,
                    "upgrade_supported": True,
                    "upgrade_status": upgrade_status,
                }
            else:
                raise ValueError("unknown vector operation")
        except Exception as error:
            response = {"error": f"{type(error).__name__}: {error}", "_rpc_error": True}
        if message.reply:
            await message.respond(json.dumps(response, separators=(",", ":")).encode())

    await server.subscribe(f"{VECTOR_SUBJECT}.*", cb=handle)
    await server.flush()
    await run_until_signal(server)


async def run_until_signal(server) -> None:
    """Drain NATS subscriptions after SIGTERM or SIGINT."""
    stopped = asyncio.Event()
    loop = asyncio.get_running_loop()
    for received in (signal.SIGTERM, signal.SIGINT):
        loop.add_signal_handler(received, stopped.set)
    await stopped.wait()
    await server.drain()


def main() -> None:
    """Start the requested model service process."""
    if len(sys.argv) != 2 or sys.argv[1] not in {"captions", "vectors"}:
        raise SystemExit("usage: model_nats_service.py captions|vectors")
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    os.environ["PYTHONDONTWRITEBYTECODE"] = "1"
    if sys.argv[1] == "vectors":
        os.umask(0o007)
    asyncio.run(caption_service() if sys.argv[1] == "captions" else vector_service())


if __name__ == "__main__":
    main()
