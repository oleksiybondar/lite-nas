"""Verify the caption model consumes bounded File Service NATS replies."""

import asyncio
import base64
import importlib.util
import io
import json
import logging
import pathlib
import sys
import tempfile
import types
import unittest
from contextlib import ExitStack
from unittest.mock import AsyncMock, MagicMock, patch

import model_runtime


def load_model_service():
    """Load the model adapter without requiring NATS in the local test environment."""
    script = pathlib.Path(__file__).with_name("model_nats_service.py")
    spec = importlib.util.spec_from_file_location("caption_nats_for_test", script)
    if spec is None or spec.loader is None:
        raise RuntimeError("model NATS service could not be loaded")
    module = importlib.util.module_from_spec(spec)
    with patch.dict(sys.modules, {"nats": types.ModuleType("nats")}):
        spec.loader.exec_module(module)
    return module


class FileReplyServer:
    """Return one controlled File Service reply for an image source request."""

    def __init__(self, data: bytes):
        """Keep the source bytes only within this test fixture."""
        self.data = data

    async def request(self, subject: str, payload: bytes, timeout: int):
        """Answer a correctly addressed chunk read with the requested suffix."""
        if subject != "file-service.rpc.source.read" or timeout != 30:
            raise AssertionError("unexpected file RPC")
        offset = json.loads(payload)["offset"]
        response = {
            "size": len(self.data),
            "identity": "file-v1",
            "data": base64.b64encode(self.data[offset:offset + 8 * 1024 * 1024]).decode(),
        }
        return types.SimpleNamespace(data=json.dumps(response).encode())


class ModelCaptionSourceTests(unittest.TestCase):
    """Check source assembly and validation before caption inference."""

    def test_reads_one_source(self):
        """A valid grant and path assemble a source spanning two chunks."""
        module = load_model_service()
        source = b"x" * (8 * 1024 * 1024) + b"y"
        result = asyncio.run(module.read_caption_source(
            FileReplyServer(source), {"path": "/photos/image.jpg", "grant": "g" * 43}
        ))
        with result, result.getbuffer() as view:
            self.assertEqual(view, source)

    def test_reads_source_at_100_mib_limit(self):
        """A 100 MiB source is accepted and assembled from bounded chunks."""
        module = load_model_service()
        source = b"x" * (100 << 20)
        result = asyncio.run(module.read_caption_source(
            FileReplyServer(source), {"path": "/photos/image.png", "grant": "g" * 43}
        ))
        with result, result.getbuffer() as view:
            self.assertEqual(view, source)

    def test_rejects_source_above_100_mib(self):
        """A reported source larger than 100 MiB is rejected on the first chunk."""
        module = load_model_service()
        server = AsyncMock()
        server.request.return_value = types.SimpleNamespace(data=json.dumps({
            "size": (100 << 20) + 1, "identity": "file-v1", "data": "eA==",
        }).encode())
        with self.assertRaisesRegex(ValueError, "invalid caption file reply"):
            asyncio.run(module.read_caption_source(
                server, {"path": "/photos/image.jpg", "grant": "g" * 43}
            ))

    def test_rejects_unclean_path(self):
        """An unclean source path is rejected before a File Service request."""
        module = load_model_service()
        with self.assertRaisesRegex(ValueError, "invalid caption source"):
            asyncio.run(module.read_caption_source(
                FileReplyServer(b"image"), {"path": "/photos/../image.jpg", "grant": "g" * 43}
            ))


async def run_caption_rpc(operation, loader, source=None):
    """Run a single caption RPC against a controlled service lifecycle."""
    module = load_model_service()
    server = MagicMock()
    server.subscribe = AsyncMock()
    server.flush = AsyncMock()
    server.request = AsyncMock(return_value=types.SimpleNamespace(data=b'{"enabled":true}'))
    message = types.SimpleNamespace(
        subject=f"moments.captions.rpc.{operation}",
        data=b"{}",
        reply="inbox",
        respond=AsyncMock(),
    )
    result = {}

    async def drive(_server, failed):
        """Deliver the RPC after the handler is registered."""
        handler = server.subscribe.call_args.kwargs["cb"]
        await handler(message)
        result["response"] = json.loads(message.respond.call_args.args[0])
        result["failed"] = failed.is_set()

    with (
        patch.object(module, "read_config", return_value={"storage": {"caption_script": "enabled"}}),
        patch.object(module, "read_messaging_config", return_value=("tls://nats", None)),
        patch.object(module.nats, "connect", AsyncMock(return_value=server), create=True),
        patch.object(module, "run_until_signal", side_effect=drive),
        patch.object(module, "read_caption_source", AsyncMock(side_effect=source)),
        patch("caption_image.load_model", loader),
        patch.dict("os.environ", {"LITE_NAS_CAPTION_MODEL_DIR": "/caption-test-model"}),
    ):
        await module.caption_service()
    return result


class CaptionServiceTests(unittest.IsolatedAsyncioTestCase):
    """Check caption status and failure handling at the NATS boundary."""

    async def test_status_reports_smolvlm(self):
        """An initialized caption worker reports its actual model variant."""
        result = await run_caption_rpc("status", MagicMock(return_value=object()))
        self.assertEqual(result["response"]["variant"], "SmolVLM-256M-Instruct")

    async def test_reload_failure_stops_worker(self):
        """A failed reload requests a worker restart instead of reporting readiness."""
        result = await run_caption_rpc("reload", MagicMock(side_effect=RuntimeError("load failed")))
        self.assertTrue(result["failed"])

    async def test_status_does_not_load_caption_model(self):
        """IR-004: UI status never constructs caption sessions."""
        loader = MagicMock(side_effect=RuntimeError("must not load"))
        await run_caption_rpc("status", loader)
        loader.assert_not_called()

    async def test_source_failure_does_not_stop_worker(self):
        """A transient File Service failure fails the RPC without restarting the model."""
        result = await run_caption_rpc("caption", MagicMock(return_value=object()), TimeoutError("unavailable"))
        self.assertFalse(result["failed"])


async def run_worker_sequence(kind, operations, offload=True):
    """Drive real worker handlers with fake inference, metadata, clock, and NATS."""
    module = load_model_service()
    if kind == "translate":
        spec = importlib.util.spec_from_file_location(
            "translation_nats_for_test",
            pathlib.Path(__file__).with_name("translate_nats_service.py"),
        )
        if spec is None or spec.loader is None:
            raise RuntimeError("translation NATS service could not be loaded")
        translation = importlib.util.module_from_spec(spec)
        with patch.dict(sys.modules, {
            "nats": module.nats,
            "model_nats_service": module,
            "huggingface_hub": types.SimpleNamespace(snapshot_download=None),
        }):
            spec.loader.exec_module(translation)
        module = translation
    server = MagicMock(
        subscribe=AsyncMock(), flush=AsyncMock(),
        request=AsyncMock(return_value=types.SimpleNamespace(
            data=json.dumps({"enabled": offload}).encode(),
        )),
    )
    loader = MagicMock(side_effect=lambda *_args: {})
    runtimes = []
    results = []

    def create_runtime(*args):
        """Capture the worker's real runtime to simulate its idle timer."""
        runtime = model_runtime.ModelRuntime(*args)
        runtimes.append(runtime)
        return runtime

    async def drive(_server, _failed):
        """Deliver operations in order, or simulate exactly 30 idle minutes."""
        handler = server.subscribe.call_args.kwargs["cb"]
        for operation, request in operations:
            if operation == "idle":
                clock.return_value += model_runtime.IDLE_SECONDS
                runtimes[0]._expire()
                continue
            if operation == "tick":
                clock.return_value += request["seconds"]
                continue
            message = types.SimpleNamespace(
                subject=f"moments.{kind}.rpc.{'offload' if operation == 'invalid-policy' else operation}",
                data=json.dumps(request).encode(),
                reply="inbox",
                respond=AsyncMock(),
            )
            await handler(message)
            response = json.loads(message.respond.call_args.args[0])
            if operation not in {"unknown", "invalid-policy"} and response.get("_rpc_error"):
                raise RuntimeError("expected successful worker operation")
            results.append({
                "response": response,
                "loads": loader.call_count,
                "deadline": runtimes[0]._deadline,
            })

    with ExitStack() as stack:
        directory = pathlib.Path(stack.enter_context(tempfile.TemporaryDirectory()))
        (directory / ".lite-nas-revision").write_text("revision")
        clock = stack.enter_context(patch("model_runtime.monotonic", return_value=100.0))
        stack.enter_context(patch("model_runtime.threading.Timer"))
        stack.enter_context(patch.object(module, "ModelRuntime", side_effect=create_runtime))
        stack.enter_context(patch.object(module, "read_messaging_config", return_value=("tls://nats", None)))
        stack.enter_context(patch.object(module.nats, "connect", AsyncMock(return_value=server), create=True))
        stack.enter_context(patch.object(module, "run_until_signal", side_effect=drive))
        if kind == "translate":
            stack.enter_context(patch.object(module, "MODEL_ROOT", directory))
            stack.enter_context(patch.object(module, "load_model", loader))
            stack.enter_context(patch.object(module, "translate", return_value="hello"))
            stack.enter_context(patch.object(module, "detect_language", return_value="en"))
            for pair, revision in module.REVISIONS.items():
                for name in module.FILES:
                    file = directory / pair / name
                    file.parent.mkdir(parents=True, exist_ok=True)
                    file.touch()
                (directory / pair / ".lite-nas-revision").write_text(revision)
            await module.main()
        else:
            stack.enter_context(patch.object(module, "read_config", return_value={"storage": {
                "caption_script": "enabled", "embedding_script": "enabled",
            }}))
            if kind == "captions":
                stack.enter_context(patch.dict("os.environ", {"LITE_NAS_CAPTION_MODEL_DIR": str(directory)}))
                stack.enter_context(patch.object(
                    module, "read_caption_source",
                    AsyncMock(side_effect=lambda *_: io.BytesIO(b"image")),
                ))
                stack.enter_context(patch("caption_image.decode_image_buffer", return_value=object()))
                stack.enter_context(patch("caption_image.caption", return_value="a photo"))
                stack.enter_context(patch("caption_image.load_model", loader))
                await module.caption_service()
            else:
                stack.enter_context(patch("embed_text.model_directory", return_value=directory))
                stack.enter_context(patch("embed_text.embed", return_value=["vector"]))
                stack.enter_context(patch("embed_text.load_model", loader))
                await module.vector_service()
    return results


WORKER_REQUESTS = {
    "captions": ("caption", {"path": "/photo.jpg", "grant": "g" * 43}),
    "vectors": ("embed", {"texts": ["query: photo"]}),
    "translate": ("translate", {"text": "hej", "source": "da", "target": "en"}),
}


class SharedWorkerLifecycleTests(unittest.IsolatedAsyncioTestCase):
    """Verify moments-backend/IR-004 is wired into all three NATS services."""

    async def test_status_does_not_load_weights(self):
        """IR-004: metadata-only status leaves each worker cold."""
        for kind in WORKER_REQUESTS:
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [("status", {})])
                self.assertEqual(result[0]["loads"], 0)

    async def test_cold_status_reports_ready_from_metadata(self):
        """IR-004: installed metadata reports readiness without a warm model."""
        for kind in WORKER_REQUESTS:
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [("status", {})])
                self.assertTrue(result[0]["response"]["ready"])

    async def test_first_inference_loads_weights(self):
        """IR-004: the first actual task invokes each service's lazy loader."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [request])
                self.assertEqual(result[0]["loads"], 1)

    async def test_repeated_inference_reuses_weights(self):
        """IR-004: sequential tasks keep one model cache until expiry."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [request, request])
                self.assertEqual(result[-1]["loads"], 1)

    async def test_inference_reloads_after_idle(self):
        """IR-004: each still-running NATS service reloads after idle eviction."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("status", {}), ("idle", {}), ("status", {}), request,
                ])
                self.assertEqual(result[-1]["loads"], 2)

    async def test_idle_status_does_not_reload(self):
        """IR-004: UI polling after eviction leaves each cache unloaded."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [request, ("idle", {}), ("status", {})])
                self.assertEqual(result[-1]["loads"], 1)

    async def test_invalid_operation_does_not_load(self):
        """IR-004: invalid input never warms any worker's model cache."""
        for kind in WORKER_REQUESTS:
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [("unknown", {})])
                self.assertEqual(result[0]["loads"], 0)

    async def test_status_does_not_extend_idle_timer(self):
        """IR-004: polling a warm worker cannot postpone its eviction deadline."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("tick", {"seconds": 900}), ("status", {}),
                ])
                self.assertEqual(result[0]["deadline"], result[-1]["deadline"])

    async def test_saved_disabled_policy_prevents_eviction(self):
        """IR-004: a restarted worker honors saved false before its first inference."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [request, ("idle", {}), request], offload=False)
                self.assertEqual(result[-1]["loads"], 1)

    async def test_live_disable_retains_loaded_model(self):
        """IR-004: switching off eviction keeps an already warm model available."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("offload", {"enabled": False}), ("idle", {}), request,
                ])
                self.assertEqual(result[-1]["loads"], 1)

    async def test_explicit_unload_acknowledged_by_every_worker(self):
        """IR-005: explicit unload works even when automatic idle offload is disabled."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("unload", {}),
                ], offload=False)
                self.assertEqual(result[-1]["response"], {"unloaded": True})

    async def test_explicit_unload_reloads_on_next_inference(self):
        """IR-005: every worker remains available and reloads after an explicit release."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("unload", {}), request,
                ], offload=False)
                self.assertEqual(result[-1]["loads"], 2)

    async def test_live_reenable_allows_eviction(self):
        """IR-004: re-enabling eviction releases each cache after a fresh idle interval."""
        for kind, request in WORKER_REQUESTS.items():
            with self.subTest(worker=kind):
                result = await run_worker_sequence(kind, [
                    request, ("offload", {"enabled": True}), ("idle", {}), request,
                ], offload=False)
                self.assertEqual(result[-1]["loads"], 2)

    async def test_invalid_offload_policy_is_rejected(self):
        """IR-004: each worker rejects policy values that are not JSON booleans."""
        for kind in WORKER_REQUESTS:
            for value in ("false", 0, None):
                with self.subTest(worker=kind, value=value):
                    result = await run_worker_sequence(kind, [
                        ("invalid-policy", {"enabled": value}),
                    ])
                    self.assertTrue(result[0]["response"].get("_rpc_error"))


class OffloadPolicyTests(unittest.IsolatedAsyncioTestCase):
    """Verify the bounded worker-startup and live policy contracts."""

    async def test_policy_rejects_missing_or_unknown_fields(self):
        """IR-004: live policy cannot omit enabled or include unrelated controls."""
        module = load_model_service()
        for request in ({}, {"enabled": True, "extra": 1}):
            with self.subTest(request=request):
                runtime = model_runtime.ModelRuntime("policy-test", dict)
                try:
                    with self.assertRaisesRegex(ValueError, "invalid model offload policy"):
                        await module.apply_offload_policy(runtime, request)
                finally:
                    runtime.close()

    async def test_startup_policy_failure_is_not_silently_defaulted(self):
        """IR-004: an unavailable policy owner must fail initialization explicitly."""
        module = load_model_service()
        server = types.SimpleNamespace(request=AsyncMock(side_effect=TimeoutError("unavailable")))
        runtime = model_runtime.ModelRuntime("policy-test", dict)
        try:
            with self.assertRaisesRegex(TimeoutError, "unavailable"):
                await module.initialize_offload_policy(server, runtime)
        finally:
            runtime.close()

    async def test_unload_rejects_unknown_fields(self):
        """IR-005: unload accepts only an empty object, before modifying resources."""
        module = load_model_service()
        runtime = model_runtime.ModelRuntime("unload-test", dict)
        try:
            with self.assertRaisesRegex(ValueError, "invalid model unload request"):
                await module.unload_model(runtime, {"enabled": False})
        finally:
            runtime.close()

    async def test_startup_policy_rejects_invalid_reply(self):
        """IR-004: a malformed saved-policy reply cannot silently enable eviction."""
        module = load_model_service()
        server = types.SimpleNamespace(
            request=AsyncMock(return_value=types.SimpleNamespace(data=b'{"enabled":"false"}')),
        )
        runtime = model_runtime.ModelRuntime("policy-test", dict)
        try:
            with self.assertRaisesRegex(ValueError, "invalid model offload policy"):
                await module.initialize_offload_policy(server, runtime)
        finally:
            runtime.close()


class WorkerLoggingTests(unittest.TestCase):
    """Verify the format used by dedicated model worker host log files."""

    def test_worker_formats_rfc5424_warning(self):
        """A warning becomes one RFC 5424 line with the worker identity."""
        module = load_model_service()
        record = logging.LogRecord("moments", logging.WARNING, __file__, 1, "warning", (), None)
        output = module.WorkerLogFormatter("captions").format(record)
        self.assertRegex(output, r"^<12>1 \S+ \S+ moments-captions \d+ - - warning$")


if __name__ == "__main__":
    unittest.main()
