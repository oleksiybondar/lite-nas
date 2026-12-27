"""Verify Docker image AIDE selection excludes classic writable layers."""

import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).resolve().parents[1] / "deploy/refresh-docker-aide-rules.py"
sys.dont_write_bytecode = True
SPEC = importlib.util.spec_from_file_location("refresh_docker_aide_rules", SCRIPT)
assert SPEC is not None and SPEC.loader is not None
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class DockerAIDERulesTest(unittest.TestCase):
    """Exercise the generated rule inventory against a small fake store."""

    def test_refresh_selects_only_image_layers(self) -> None:
        """Writable and symlinked layer directories stay outside the policy."""
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            layers = root / "overlay2"
            layers.mkdir()
            layerdb = root / "layerdb"
            layerdb.mkdir()
            committed = layers / ("a" * 64)
            (committed / "diff").mkdir(parents=True)
            (committed / "link").write_text("A" * 26, encoding="ascii")
            (layerdb / ("d" * 64)).mkdir()
            (layerdb / ("d" * 64) / "cache-id").write_text("a" * 64, encoding="ascii")
            writable = layers / ("b" * 64)
            (writable / "diff").mkdir(parents=True)
            (layers / ("c" * 64)).symlink_to(committed, target_is_directory=True)
            template = root / "template"
            template.write_text("# static\n", encoding="utf-8")
            target = root / "policy"

            MODULE.refresh(template, target, layerdb, layers)

            self.assertEqual(
                target.read_text(encoding="utf-8"),
                f"# static\n{committed}/(link|lower)$ f LiteNASDockerImage\n"
                f"{committed}/diff(/.*)?$ LiteNASDockerImage\n"
                f"{layers}/l/{'A' * 26}$ l LiteNASDockerImage\n",
            )

    def test_refresh_preserves_unchanged_policy(self) -> None:
        """Repeated deployment does not change AIDE-observed file metadata."""
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            layers = root / "overlay2"
            layers.mkdir()
            layerdb = root / "layerdb"
            layerdb.mkdir()
            template = root / "template"
            template.write_text("# static\n", encoding="utf-8")
            target = root / "policy"
            MODULE.refresh(template, target, layerdb, layers)
            first_inode = target.stat().st_ino

            MODULE.refresh(template, target, layerdb, layers)

            self.assertEqual(target.stat().st_ino, first_inode)


if __name__ == "__main__":
    unittest.main()
