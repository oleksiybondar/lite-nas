"""Expose bounded, offline Moments language detection and translation over NATS."""

import asyncio
import json
import logging
import os

import nats

from ai_input import decode_model_input, valid_ai_text

from model_nats_service import (
    apply_offload_policy,
    configure_worker_logging,
    initialize_offload_policy,
    read_messaging_config,
    run_until_signal,
    unload_model,
)
from model_runtime import ModelRuntime
from install_translation_models import FILES, REVISIONS
from translate_text import LANGUAGES, MODEL_ID, MODEL_ROOT, detect_language, load_model, translate


async def main() -> None:
    """Serve one translation at a time and drain replies on shutdown."""
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    url, tls_context = read_messaging_config("translate")
    server = await nats.connect(servers=[url.replace("tls://", "nats://")], tls=tls_context)
    runtime = ModelRuntime("translation", load_model)
    failed = asyncio.Event()

    async def handle(message) -> None:
        """Validate every RPC field before running language inference."""
        fatal = False
        operation = ""
        inference_started = False
        try:
            request = decode_model_input(message.data, 32 * 1024)
            operation = message.subject.rsplit(".", 1)[-1]
            if operation == "offload":
                response = await apply_offload_policy(runtime, request)
            elif operation == "unload":
                response = await unload_model(runtime, request)
            elif operation == "status" and not request:
                ready = all(
                    (MODEL_ROOT / pair / ".lite-nas-revision").is_file()
                    and (MODEL_ROOT / pair / ".lite-nas-revision").read_text().strip() == REVISIONS[pair]
                    and all((MODEL_ROOT / pair / name).is_file() for name in FILES)
                    for pair in REVISIONS
                )
                response = {"ready": ready, "configured": ready, "variant": "opus-mt-onnx", "version": "pinned", "processes": 1}
            elif operation == "detect" and set(request) == {"text"}:
                text = request["text"]
                if not valid_ai_text(text, 16_000, 4000):
                    raise ValueError("invalid text")
                inference_started = True
                response = {"language": await asyncio.to_thread(
                    runtime.run, lambda loaded: detect_language(text, loaded)
                )}
            elif operation == "translate" and set(request) == {"text", "source", "target"}:
                text = request["text"]
                if not valid_ai_text(text, 16_000, 4000):
                    raise ValueError("invalid text")
                source, target = request["source"], request["target"]
                if not isinstance(source, str) or not isinstance(target, str) or source not in LANGUAGES or target not in LANGUAGES:
                    raise ValueError("unsupported language")
                inference_started = True
                value = await asyncio.to_thread(
                    runtime.run, lambda loaded: translate(text, source, target, loaded)
                )
                response = {"value": value, "model": MODEL_ID}
            else:
                raise ValueError("unknown translation operation")
        except ValueError:
            response = {"error": "translation request failed", "_rpc_error": True}
            fatal = inference_started
            if inference_started:
                logging.warning("translation RPC failed during inference")
            else:
                logging.warning("security_audit event=invalid_translation_request")
        except Exception:
            response = {"error": "translation request failed", "_rpc_error": True}
            fatal = operation in {"detect", "translate"}
            logging.exception("translation RPC failed")
        if message.reply:
            await message.respond(json.dumps(response, separators=(",", ":")).encode())
        if fatal:
            failed.set()

    try:
        await initialize_offload_policy(server, runtime)
        await server.subscribe("moments.translate.rpc.*", cb=handle)
        await server.flush()
        await run_until_signal(server, failed)
    finally:
        await asyncio.to_thread(runtime.close)


if __name__ == "__main__":
    configure_worker_logging("translate")
    logging.info("translation worker starting")
    try:
        asyncio.run(main())
    except Exception:
        logging.exception("translation worker stopped with error")
        raise
