"""Verify offline translation boundaries and pinned ONNX model installation."""

import hashlib
import importlib.util
import pathlib
import sys
import tempfile
import types
import unittest
from unittest.mock import Mock, call, patch

import translate_text


def load_installer():
    """Load the installer without requiring the optional hub package."""
    spec = importlib.util.spec_from_file_location(
        "translation_installer_for_test",
        pathlib.Path(__file__).with_name("install_translation_models.py"),
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("translation installer could not be loaded")
    module = importlib.util.module_from_spec(spec)
    with patch.dict(sys.modules, {"huggingface_hub": types.SimpleNamespace(snapshot_download=None)}):
        spec.loader.exec_module(module)
    return module


class TranslationWorkerTests(unittest.TestCase):
    """Verify translation validation and English pivot behavior."""

    def test_rejects_unsupported_language(self):
        """Unsupported source languages are rejected before loading a model."""
        with self.assertRaisesRegex(ValueError, "unsupported language"):
            translate_text.translate("hello", "fr", "en")

    def test_same_language_preserves_text(self):
        """A same-language request returns the original without loading a model."""
        self.assertEqual(translate_text.translate("hello", "en", "en"), "hello")

    def test_ukrainian_to_danish_uses_english_pivot(self):
        """Non-English directions run through the two configured English pairs."""
        original = translate_text.translate
        with patch.object(translate_text, "translate", side_effect=["hello", "hej"]) as translate:
            original("привіт", "uk", "da")
            self.assertEqual(translate.call_args_list, [
                call("привіт", "uk", "en", {}),
                call("hello", "en", "da", {}),
            ])

    def test_pivot_shares_direction_cache(self):
        """IR-004: both pivot steps populate the same runtime-owned cache."""
        original = translate_text.translate
        loaded = {}
        with patch.object(translate_text, "translate", side_effect=["hello", "hej"]) as translate:
            original("привіт", "uk", "da", loaded)
            self.assertTrue(all(item.args[3] is loaded for item in translate.call_args_list))

    def test_reuses_direction_sessions(self):
        """IR-004: two translations in one direction load its graphs only once."""
        import numpy as np

        tokenizer = Mock(return_value={"attention_mask": np.ones((1, 1))})
        tokenizer.decode.return_value = "hello"
        encoder = Mock()
        encoder.run.return_value = [np.zeros((1, 1, 1))]
        decoder = Mock()
        decoder.run.return_value = [np.array([[[0.0, 0.0, 1.0]]])]
        config = {"decoder_start_token_id": 1, "pad_token_id": 0, "eos_token_id": 2}
        loaded = translate_text.load_model()
        with patch.object(
            translate_text, "load_direction",
            return_value=(tokenizer, config, encoder, decoder),
        ) as loader:
            translate_text.translate("hej", "da", "en", loaded)
            translate_text.translate("hej igen", "da", "en", loaded)
            loader.assert_called_once_with("da-en")

    def test_direction_switch_evicts_previous_sessions(self):
        """IR-004: translation retains only one direction's encoder and decoder."""
        loaded = {"uk-en": object()}
        with (
            patch.object(translate_text, "load_direction", return_value=object()),
            patch.object(translate_text, "release_memory") as release,
        ):
            translate_text._cached_direction("en-da", loaded)
        self.assertEqual((set(loaded), release.call_count), ({"en-da"}, 1))

    def test_detector_reuses_owned_classifier(self):
        """IR-004: detection reuses an explicitly owned, unloadable classifier."""
        identifier = Mock()
        identifier.classify.return_value = ("en", 1.0)
        factory = Mock(return_value=identifier)
        module = types.SimpleNamespace(
            LanguageIdentifier=types.SimpleNamespace(from_modelstring=factory),
            model=b"model",
        )
        loaded = translate_text.load_model()
        with patch.dict(sys.modules, {"langid.langid": module}):
            translate_text.detect_language("hello", loaded)
            translate_text.detect_language("hello again", loaded)
        factory.assert_called_once_with(b"model")


class TranslationInstallerTests(unittest.TestCase):
    """Verify that reused model files match their pinned hashes."""

    def test_rejects_modified_file(self):
        """A modified graph prevents a completed model from being reused."""
        installer = load_installer()
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            for name in installer.FILES:
                file = directory / name
                file.parent.mkdir(parents=True, exist_ok=True)
                file.write_bytes(name.encode())
            (directory / ".lite-nas-revision").write_text(installer.REVISIONS["uk-en"])
            hashes = tuple(hashlib.sha256(name.encode()).hexdigest() for name in installer.FILES)
            (directory / installer.FILES[-1]).write_bytes(b"modified")
            with patch.dict(installer.HASHES, {"uk-en": hashes}):
                self.assertFalse(installer.valid_model(directory, "uk-en"))


if __name__ == "__main__":
    unittest.main()
