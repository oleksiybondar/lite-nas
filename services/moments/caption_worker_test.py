"""Local unit tests for the optional Moments caption worker inputs and weights."""

import base64
import binascii
import hashlib
import importlib.util
import pathlib
import sys
import tempfile
import types
import unittest
from unittest.mock import MagicMock, patch

import caption_image


def make_caption_sessions():
    """Create bounded ONNX session doubles for a two-step generation."""
    import numpy as np

    tokenizer = MagicMock()
    tokenizer.encode.return_value = [caption_image.IMAGE_TOKEN_ID] * 64
    tokenizer.decode.return_value = "Two cats"
    embedding = MagicMock()
    embedding.run.side_effect = [
        [np.zeros((1, 64, 576), dtype=np.float32)],
        [np.zeros((1, 1, 576), dtype=np.float32)],
    ]
    vision = MagicMock()
    vision.run.return_value = [np.zeros((1, 64, 576), dtype=np.float32)]
    decoder = MagicMock()
    decoder.get_outputs.return_value = [types.SimpleNamespace(name="logits")] + [
        types.SimpleNamespace(name=f"present.{layer}.{kind}")
        for layer in range(30)
        for kind in ("key", "value")
    ]
    first = np.zeros((1, 1, 49280), dtype=np.float32)
    first[0, 0, 42] = 1
    second = np.zeros((1, 1, 49280), dtype=np.float32)
    second[0, 0, 49279] = 1
    cache = [np.zeros((1, 3, 64, 64), dtype=np.float32) for _ in range(60)]
    decoder.run.side_effect = [[first, *cache], [second, *cache]]
    return tokenizer, (embedding, vision, decoder)


def load_installer():
    """Load the optional installer with a controlled Hugging Face dependency."""
    hub = types.SimpleNamespace(snapshot_download=lambda **_kwargs: None)
    script = pathlib.Path(__file__).with_name("install_caption_model.py")
    spec = importlib.util.spec_from_file_location("caption_installer_for_test", script)
    if spec is None or spec.loader is None:
        raise RuntimeError("caption installer could not be loaded")
    with patch.dict(sys.modules, {"huggingface_hub": hub}):
        installer = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(installer)
    return installer


def make_model_fixture(model_dir, installer):
    """Create a tiny complete model with replacement checksums for reuse tests."""
    model_dir.mkdir()
    files = {name: name.encode() for name in installer.FILE_SHA256}
    for name, data in files.items():
        (model_dir / name).parent.mkdir(parents=True, exist_ok=True)
        (model_dir / name).write_bytes(data)
    (model_dir / ".lite-nas-revision").write_text(installer.MODEL_REVISION)
    return {name: hashlib.sha256(data).hexdigest() for name, data in files.items()}


class OversizeImage:
    """Expose dimensions that exceed the worker's pixel limit before decoding."""

    width = 11_000
    height = 10_000

    def __enter__(self):
        """Return this controlled image from Pillow's context manager."""
        return self

    def __exit__(self, *_args):
        """Leave the controlled image without suppressing errors."""
        return False


class CaptionWorkerTests(unittest.TestCase):
    """Verify that untrusted image input is rejected before inference."""

    def test_rejects_invalid_base64(self):
        """Malformed encoded bytes must not reach the image decoder."""
        image_module = types.SimpleNamespace(DecompressionBombWarning=Warning)
        with patch.dict(sys.modules, {"PIL": types.SimpleNamespace(Image=image_module)}):
            with self.assertRaises(binascii.Error):
                caption_image.decode_image("!")

    def test_rejects_excessive_image_pixels(self):
        """A small compressed input cannot expand beyond the pixel limit."""
        image_module = types.SimpleNamespace(
            DecompressionBombWarning=Warning,
            open=lambda *_args, **_kwargs: OversizeImage(),
        )
        with patch.dict(sys.modules, {"PIL": types.SimpleNamespace(Image=image_module)}):
            with self.assertRaisesRegex(ValueError, "image exceeds pixel limit"):
                caption_image.decode_image(base64.b64encode(b"image").decode())

    def test_accepts_large_camera_jpeg(self):
        """A 100 MiB, 80 MP camera image must reach decoding within the limit."""
        image = MagicMock()
        image.width = 10_000
        image.height = 8_000
        image.__enter__.return_value = image
        image.convert.return_value = "decoded"
        image_module = types.SimpleNamespace(
            DecompressionBombWarning=Warning,
            open=lambda *_args, **_kwargs: image,
        )
        with (
            patch.dict(sys.modules, {"PIL": types.SimpleNamespace(Image=image_module)}),
            patch.object(caption_image.base64, "b64decode", return_value=b"x" * (100 << 20)),
        ):
            self.assertEqual(caption_image.decode_image("encoded"), "decoded")

    def test_rejects_image_above_byte_limit(self):
        """An image larger than 100 MiB is rejected before decoding."""
        with self.assertRaisesRegex(ValueError, "image exceeds byte limit"):
            caption_image.decode_image_bytes(b"x" * ((100 << 20) + 1))

    def test_request_limit_accepts_base64_image_at_byte_limit(self):
        """The stdin request bound fits a base64-encoded 100 MiB image and JSON framing."""
        encoded_size = 4 * (((100 << 20) + 2) // 3)
        self.assertGreaterEqual(caption_image.MAX_REQUEST_BYTES, encoded_size + len('{"image":""}\n'))

    def test_caption_decodes_generated_tokens(self):
        """A model response is decoded after its end-of-utterance token."""
        from PIL import Image

        model = make_caption_sessions()
        self.assertEqual(caption_image.caption(Image.new("RGB", (4, 4)), model), "Two cats")

    def test_caption_uses_decoder_cache(self):
        """A second decoder step uses the previous step's key-value cache."""
        from PIL import Image

        model = make_caption_sessions()
        caption_image.caption(Image.new("RGB", (4, 4)), model)
        decoder = model[1][2]
        self.assertEqual(decoder.run.call_args_list[1].args[1]["past_key_values.0.key"].shape[2], 64)

    def test_caption_rejects_incorrect_vision_shape(self):
        """An incompatible vision graph fails before decoder inference."""
        import numpy as np
        from PIL import Image

        model = make_caption_sessions()
        model[1][1].run.return_value = [np.zeros((1, 63, 576), dtype=np.float32)]
        with self.assertRaisesRegex(ValueError, "invalid caption model image features"):
            caption_image.caption(Image.new("RGB", (4, 4)), model)


class CaptionInstallerTests(unittest.TestCase):
    """Verify pinned model weights without importing the optional hub package."""

    def test_rejects_different_onnx_bytes(self):
        """A local weights file with a different digest must fail validation."""
        installer = load_installer()
        with tempfile.TemporaryDirectory() as directory:
            model = pathlib.Path(directory, "model")
            hashes = make_model_fixture(model, installer)
            (model / "onnx/vision_encoder_quantized.onnx").write_bytes(b"different weights")
            with patch.object(installer, "FILE_SHA256", hashes):
                self.assertFalse(installer.valid_model(model))

    def test_reuses_installed_model_on_subsequent_deploy(self):
        """A verified protected model never asks the hub to download again."""
        installer = load_installer()
        with tempfile.TemporaryDirectory() as directory:
            target = pathlib.Path(directory, "protected")
            hashes = make_model_fixture(target, installer)
            with (
                patch.object(installer, "FILE_SHA256", hashes),
                patch.object(
                    installer, "snapshot_download", side_effect=AssertionError("downloaded")
                ),
                patch.object(sys, "argv", ["install_caption_model.py", str(target)]),
            ):
                installer.main()
                self.assertTrue(installer.valid_model(target))

    def test_rejects_changed_configuration(self):
        """A changed configuration cannot be used as the pinned model."""
        installer = load_installer()
        with tempfile.TemporaryDirectory() as directory:
            model = pathlib.Path(directory, "model")
            hashes = make_model_fixture(model, installer)
            (model / "config.json").write_bytes(b"changed")
            with patch.object(installer, "FILE_SHA256", hashes):
                self.assertFalse(installer.valid_model(model))

    def test_rejects_linked_model_graph(self):
        """A symlink cannot stand in for a pinned ONNX file."""
        installer = load_installer()
        with tempfile.TemporaryDirectory() as directory:
            model = pathlib.Path(directory, "model")
            hashes = make_model_fixture(model, installer)
            graph = model / "onnx/vision_encoder_quantized.onnx"
            original = graph.with_name("original.onnx")
            graph.rename(original)
            graph.symlink_to(original)
            with patch.object(installer, "FILE_SHA256", hashes):
                self.assertFalse(installer.valid_model(model))


if __name__ == "__main__":
    unittest.main()
