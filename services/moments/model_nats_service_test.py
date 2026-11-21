"""Verify the caption model consumes bounded File Service NATS replies."""

import asyncio
import base64
import importlib.util
import json
import logging
import pathlib
import sys
import types
import unittest
from unittest.mock import patch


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
    """Check source assembly and validation before BLIP inference."""

    def test_reads_one_source(self):
        """A valid grant and path assemble a source spanning two chunks."""
        module = load_model_service()
        source = b"x" * (8 * 1024 * 1024) + b"y"
        result = asyncio.run(module.read_caption_source(
            FileReplyServer(source), {"path": "/photos/image.jpg", "grant": "g" * 43}
        ))
        self.assertEqual(result, source)

    def test_rejects_unclean_path(self):
        """An unclean source path is rejected before a File Service request."""
        module = load_model_service()
        with self.assertRaisesRegex(ValueError, "invalid caption source"):
            asyncio.run(module.read_caption_source(
                FileReplyServer(b"image"), {"path": "/photos/../image.jpg", "grant": "g" * 43}
            ))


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
