"""Expose bounded, offline Moments language detection and translation over NATS."""

import asyncio
import json
import logging
import os

import nats

from model_nats_service import configure_worker_logging, read_messaging_config, run_until_signal
from install_translation_models import FILES, REVISIONS
from translate_text import LANGUAGES, MODEL_ID, MODEL_ROOT, detect_language, translate


async def main() -> None:
    """Serve one translation at a time and drain replies on shutdown."""
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    url, tls_context = read_messaging_config("translate")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)
    lock = asyncio.Lock()
    failed = asyncio.Event()

    async def handle(message) -> None:
        """Validate every RPC field before running language inference."""
        fatal = False
        operation = ""
        inference_started = False
        try:
            if len(message.data) > 20_000:
                raise ValueError("request too large")
            request = json.loads(message.data)
            if not isinstance(request, dict):
                raise ValueError("invalid request fields")
            operation = message.subject.rsplit(".", 1)[-1]
            if operation == "status" and not request:
                ready = all(
                    (MODEL_ROOT / pair / ".lite-nas-revision").is_file()
                    and (MODEL_ROOT / pair / ".lite-nas-revision").read_text().strip() == REVISIONS[pair]
                    and all((MODEL_ROOT / pair / name).is_file() for name in FILES)
                    for pair in REVISIONS
                )
                response = {"ready": ready, "configured": ready, "variant": "opus-mt", "version": "pinned", "processes": 1}
            elif operation == "detect" and set(request) == {"text"}:
                text = request["text"]
                if not isinstance(text, str) or not text.strip() or len(text) > 4000:
                    raise ValueError("invalid text")
                inference_started = True
                response = {"language": await asyncio.to_thread(detect_language, text)}
            elif operation == "translate" and set(request) == {"text", "source", "target"}:
                text = request["text"]
                if not isinstance(text, str) or not text.strip() or len(text) > 4000:
                    raise ValueError("invalid text")
                source, target = request["source"], request["target"]
                if not isinstance(source, str) or not isinstance(target, str) or source not in LANGUAGES or target not in LANGUAGES:
                    raise ValueError("unsupported language")
                async with lock:
                    inference_started = True
                    value = await asyncio.to_thread(translate, text, source, target)
                response = {"value": value, "model": MODEL_ID}
            else:
                raise ValueError("unknown translation operation")
        except ValueError as error:
            response = {"error": f"{type(error).__name__}: {error}", "_rpc_error": True}
            fatal = inference_started
            if inference_started:
                logging.warning("translation RPC failed during inference")
            else:
                logging.warning("security_audit event=invalid_translation_request")
        except Exception as error:
            response = {"error": f"{type(error).__name__}: {error}", "_rpc_error": True}
            fatal = operation in {"detect", "translate"}
            logging.exception("translation RPC failed")
        if message.reply:
            await message.respond(json.dumps(response, separators=(",", ":")).encode())
        if fatal:
            failed.set()

    await server.subscribe("moments.translate.rpc.*", cb=handle)
    await server.flush()
    await run_until_signal(server, failed)


if __name__ == "__main__":
    configure_worker_logging("translate")
    logging.info("translation worker starting")
    try:
        asyncio.run(main())
    except Exception:
        logging.exception("translation worker stopped with error")
        raise
