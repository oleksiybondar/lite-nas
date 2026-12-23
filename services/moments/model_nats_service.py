"""Serve Moments model inference over bounded NATS request/reply subjects."""

import asyncio
import base64
import configparser
import datetime
import io
import json
import logging
import os
import pathlib
import posixpath
import re
import signal
import socket
import ssl
import sys

import nats

from ai_input import decode_model_input, safe_ai_encoding
from model_runtime import ModelRuntime

MAX_IMAGE_BYTES = 100 * 1024 * 1024
MAX_TEXT_REQUEST_BYTES = 4 * 1024 * 1024
FILE_CHUNK_BYTES = 8 * 1024 * 1024
CAPTION_SUBJECT = "moments.captions.rpc"
VECTOR_SUBJECT = "moments.vectors.rpc"
CONFIG_PATH = "/etc/lite-nas/moments.conf"
WORKER_LOG_FILES = {
    "captions": "/var/log/lite-nas/moments-captions.log",
    "vectors": "/var/log/lite-nas/moments-vectors.log",
    "translate": "/var/log/lite-nas/moments-translate.log",
}


class WorkerLogFormatter(logging.Formatter):
    """Render one worker record as a single-line RFC 5424 host log entry."""

    def __init__(self, service: str):
        """Bind the process header to the worker's fixed service name."""
        super().__init__()
        self.service = f"moments-{service}"

    def format(self, record: logging.LogRecord) -> str:
        """Format severity, UTC timestamp, process identity, and safe message text."""
        if record.levelno >= logging.ERROR:
            severity = 3
        elif record.levelno >= logging.WARNING:
            severity = 4
        elif record.levelno >= logging.INFO:
            severity = 6
        else:
            severity = 7
        timestamp = datetime.datetime.fromtimestamp(
            record.created, datetime.timezone.utc
        ).isoformat(timespec="milliseconds").replace("+00:00", "Z")
        message = record.getMessage()
        if record.exc_info:
            message += " " + self.formatException(record.exc_info)
        message = " ".join(message.split())
        host = "_".join(socket.gethostname().split()) or "-"
        return f"<{8 + severity}>1 {timestamp} {host} {self.service} {os.getpid()} - - {message}"


def configure_worker_logging(service: str) -> None:
    """Open only this worker's pre-created host log and apply shared log level."""
    if service not in WORKER_LOG_FILES:
        raise ValueError("unknown Moments model worker")
    section = read_config()["logging"]
    if section.get("format", "rfc5424").lower() != "rfc5424":
        raise ValueError("unsupported Moments model log format")
    level = section.get("level", "warn").lower()
    levels = {
        "debug": logging.DEBUG,
        "info": logging.INFO,
        "warn": logging.WARNING,
        "error": logging.ERROR,
    }
    if level not in levels:
        raise ValueError("unsupported Moments model log level")
    handler = logging.FileHandler(WORKER_LOG_FILES[service], encoding="utf-8")
    handler.setFormatter(WorkerLogFormatter(service))
    logging.basicConfig(level=levels[level], handlers=[handler], force=True)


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


async def apply_offload_policy(runtime: ModelRuntime, request: dict) -> dict:
    """Validate a policy boundary and apply it without warming the model cache."""
    if set(request) != {"enabled"} or not isinstance(request["enabled"], bool):
        raise ValueError("invalid model offload policy")
    await asyncio.to_thread(runtime.set_offload, request["enabled"])
    return {"enabled": request["enabled"]}


async def initialize_offload_policy(server, runtime: ModelRuntime) -> None:
    """Fetch persisted policy before accepting inference; never silently default on errors."""
    reply = await server.request("moments.rpc.settings.offload", b"{}", timeout=10)
    await apply_offload_policy(runtime, decode_model_input(reply.data, 1024))


async def unload_model(runtime: ModelRuntime, request: dict) -> dict:
    """Validate an explicit unload and acknowledge only after resources are released."""
    if request:
        raise ValueError("invalid model unload request")
    await asyncio.to_thread(runtime.unload)
    return {"unloaded": True}


async def read_caption_source(server, request: dict) -> io.BytesIO:
    """Assemble one grant-scoped source in the buffer Pillow will read directly."""
    if set(request) != {"path", "grant"}:
        raise ValueError("invalid caption source")
    path = request["path"]
    grant = request["grant"]
    if (
        not safe_ai_encoding(path)
        or any(char in path for char in "\r\n\t")
        or not path.startswith("/")
        or path.startswith("//")
        or len(path.encode("utf-8")) > 4096
        or posixpath.normpath(path) != path
        or "\x00" in path
        or not isinstance(grant, str)
        or re.fullmatch(r"[A-Za-z0-9_-]{43}", grant) is None
    ):
        raise ValueError("invalid caption source")
    image = io.BytesIO()
    size = None
    identity = None
    while size is None or image.tell() < size:
        reply = await server.request(
            "file-service.rpc.source.read",
            json.dumps({"path": path, "grant": grant, "offset": image.tell()}).encode(),
            timeout=30,
        )
        chunk = json.loads(reply.data)
        if chunk.get("_rpc_error"):
            if chunk.get("error") == "caption grant rejected":
                raise ValueError("caption grant rejected")
            raise ValueError("caption source unavailable")
        reported_size = chunk.get("size")
        reported_identity = chunk.get("identity")
        encoded = chunk.get("data")
        if (
            not isinstance(reported_size, int)
            or isinstance(reported_size, bool)
            or not 1 <= reported_size <= MAX_IMAGE_BYTES
            or not isinstance(reported_identity, str)
            or not reported_identity
            or not isinstance(encoded, str)
            or len(encoded) > FILE_CHUNK_BYTES * 4 // 3 + 8
        ):
            raise ValueError("invalid caption file reply")
        if size is None:
            size, identity = reported_size, reported_identity
        if size != reported_size or identity != reported_identity:
            raise ValueError("caption source changed during read")
        data = base64.b64decode(encoded, validate=True)
        if not data or len(data) != min(FILE_CHUNK_BYTES, size - image.tell()):
            raise ValueError("invalid caption file chunk")
        image.write(data)
    return image


async def caption_service() -> None:
    """Keep caption RPC available while owning SmolVLM only on demand."""
    import caption_image

    model_dir = os.environ.get("LITE_NAS_CAPTION_MODEL_DIR", caption_image.MODEL_DIR)
    configured = bool(read_config()["storage"].get("caption_script", ""))
    runtime = ModelRuntime("caption", lambda: caption_image.load_model(model_dir))

    url, tls_context = read_messaging_config("captions")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)
    failed = asyncio.Event()

    async def handle(message) -> None:
        """Validate one RPC operation and answer its NATS reply inbox."""
        fatal = False
        operation = ""
        inference_started = False
        try:
            operation = message.subject.rsplit(".", 1)[-1]
            request = decode_model_input(message.data, 32 * 1024)
            if operation == "offload":
                response = await apply_offload_policy(runtime, request)
            elif operation == "unload":
                response = await unload_model(runtime, request)
            elif operation == "caption":
                if not configured:
                    raise RuntimeError("caption model is disabled")
                with await read_caption_source(server, request) as source:
                    image = caption_image.decode_image_buffer(source)
                inference_started = True
                result = await asyncio.to_thread(
                    runtime.run, lambda loaded: caption_image.caption(image, loaded)
                )
                response = {"caption": result}
            elif operation == "status" and not request:
                marker = os.path.join(model_dir, ".lite-nas-revision")
                version = (
                    pathlib.Path(marker).read_text(encoding="utf-8")[:64].strip()
                    if os.path.isfile(marker)
                    else ""
                )
                response = {
                    "ready": configured and bool(version),
                    "configured": configured,
                    "version": version,
                    "variant": "SmolVLM-256M-Instruct",
                    "processes": 1,
                }
            elif operation == "reload" and not request:
                if not configured:
                    raise RuntimeError("caption model is disabled")
                await asyncio.to_thread(runtime.reload)
                response = {
                    "ready": True,
                    "configured": True,
                    "version": "",
                    "processes": 1,
                }
            else:
                raise ValueError("unknown caption operation")
        except ValueError as error:
            if str(error) == "caption grant rejected":
                response = {"caption": "", "grant_rejected": True}
                logging.warning("security_audit event=caption_grant_rejected")
            else:
                response = {"error": "model request failed", "_rpc_error": True}
                fatal = inference_started
                if inference_started:
                    logging.warning("caption RPC failed during inference")
                else:
                    logging.warning("security_audit event=invalid_caption_request")
        except Exception:
            response = {"error": "model request failed", "_rpc_error": True}
            fatal = inference_started or (operation == "reload" and configured)
            logging.exception("caption RPC failed")
        try:
            if message.reply:
                await message.respond(json.dumps(response, separators=(",", ":")).encode())
        finally:
            if fatal:
                failed.set()

    try:
        await initialize_offload_policy(server, runtime)
        await server.subscribe(f"{CAPTION_SUBJECT}.>", cb=handle)
        await server.flush()
        await run_until_signal(server, failed)
    finally:
        await asyncio.to_thread(runtime.close)


async def vector_service() -> None:
    """Serve vector RPC with a lazy, idle-expiring embedding model cache."""
    import embed_text

    config = read_config()
    model_name = config["storage"].get("embedding_model", "e5")
    if model_name == "embeddinggemma":
        logging.warning("EmbeddingGemma is retired; using multilingual E5")
        model_name = "e5"
    if model_name != "e5":
        raise ValueError("invalid configured embedding model")
    configured = bool(config["storage"].get("embedding_script", ""))
    runtime = ModelRuntime("vector", lambda: embed_text.load_model(model_name))
    upgrade_lock = asyncio.Lock()
    upgrade_task: asyncio.Task | None = None
    upgrade_status = "idle"
    upgrade_error = ""
    url, tls_context = read_messaging_config("vectors")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)
    failed = asyncio.Event()

    async def run_upgrade() -> None:
        """Fetch and validate outside the inference lock, then atomically activate."""
        nonlocal upgrade_status, upgrade_error
        try:
            async with upgrade_lock:
                from upgrade_embedding_model import activate_upgrade, prepare_upgrade

                candidate, version = await asyncio.to_thread(prepare_upgrade, model_name)
                if candidate is not None:
                    await asyncio.to_thread(
                        runtime.replace, candidate,
                        lambda: activate_upgrade(model_name, version),
                    )
                    del candidate
            upgrade_status = "idle"
        except Exception as error:
            upgrade_status = "failed"
            upgrade_error = f"{type(error).__name__}: {error}"[:512]
            logging.exception("vector model upgrade failed")

    async def handle(message) -> None:
        """Validate and answer a bounded text embedding request."""
        nonlocal upgrade_task, upgrade_status, upgrade_error
        fatal = False
        operation = ""
        inference_started = False
        try:
            operation = message.subject.rsplit(".", 1)[-1]
            request = decode_model_input(
                message.data, MAX_TEXT_REQUEST_BYTES if operation == "embed" else 1024
            )
            if operation == "offload":
                response = await apply_offload_policy(runtime, request)
            elif operation == "unload":
                response = await unload_model(runtime, request)
            elif operation == "embed":
                if not configured:
                    raise RuntimeError("vector model is disabled")
                texts = embed_text.validate_request(request, model_name)
                inference_started = True
                response = {
                    "vectors": await asyncio.to_thread(
                        runtime.run, lambda loaded: embed_text.embed(texts, model_name, loaded)
                    )
                }
            elif operation == "status" and not request:
                model_root = pathlib.Path("/usr/local/lib/lite-nas/moments/e5-model")
                active = embed_text.model_directory(model_name, model_root)
                marker = active / ".lite-nas-revision"
                version = (
                    marker.read_text(encoding="utf-8")[:64].strip() if marker.is_file() else ""
                )
                response = {
                    "ready": configured and bool(version),
                    "configured": configured,
                    "variant": model_name,
                    "version": version,
                    "processes": 1,
                    "upgrade_supported": configured,
                    "upgrade_status": upgrade_status,
                    "upgrade_error": upgrade_error,
                }
            elif operation == "reload" and not request:
                if not configured:
                    raise RuntimeError("vector model is disabled")
                await asyncio.to_thread(runtime.reload)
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
            elif operation == "upgrade" and not request:
                if not configured:
                    raise RuntimeError("vector model is disabled")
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
        except ValueError:
            response = {"error": "model request failed", "_rpc_error": True}
            fatal = inference_started
            if inference_started:
                logging.warning("vector RPC failed during inference")
            else:
                logging.warning("security_audit event=invalid_vector_request")
        except Exception:
            response = {"error": "model request failed", "_rpc_error": True}
            fatal = operation == "embed" and configured
            logging.error("vector RPC failed")
        if message.reply:
            await message.respond(json.dumps(response, separators=(",", ":")).encode())
        if fatal:
            failed.set()

    try:
        await initialize_offload_policy(server, runtime)
        await server.subscribe(f"{VECTOR_SUBJECT}.*", cb=handle)
        await server.flush()
        await run_until_signal(server, failed)
    finally:
        try:
            if upgrade_task is not None:
                await upgrade_task
        finally:
            await asyncio.to_thread(runtime.close)


async def run_until_signal(server, failed=None) -> None:
    """Drain subscriptions on shutdown and fail the process after inference failure."""
    stopped = asyncio.Event()
    loop = asyncio.get_running_loop()
    for received in (signal.SIGTERM, signal.SIGINT):
        loop.add_signal_handler(received, stopped.set)
    if failed is None:
        await stopped.wait()
    else:
        signal_wait = asyncio.create_task(stopped.wait())
        failure_wait = asyncio.create_task(failed.wait())
        _, pending = await asyncio.wait(
            {signal_wait, failure_wait}, return_when=asyncio.FIRST_COMPLETED
        )
        for task in pending:
            task.cancel()
        await asyncio.gather(*pending, return_exceptions=True)
    await server.drain()
    if failed is not None and failed.is_set():
        raise RuntimeError("model inference failed; restarting service")


def main() -> None:
    """Start the requested model service process."""
    if len(sys.argv) != 2 or sys.argv[1] not in {"captions", "vectors"}:
        raise SystemExit("usage: model_nats_service.py captions|vectors")
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    os.environ["PYTHONDONTWRITEBYTECODE"] = "1"
    configure_worker_logging(sys.argv[1])
    if sys.argv[1] == "vectors":
        os.umask(0o007)
    logging.info("model worker starting")
    try:
        asyncio.run(caption_service() if sys.argv[1] == "captions" else vector_service())
    except Exception:
        logging.exception("model worker stopped with error")
        raise


if __name__ == "__main__":
    main()
