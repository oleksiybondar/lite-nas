"""Exercise package upgrade from monolithic rules to complete drop-ins."""

import json
import subprocess
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).with_name("migrate-rule-dropins.py")


class MigrateRuleDropinsTest(unittest.TestCase):
    """Check that migration retains host edits and new packaged detections."""

    def setUp(self) -> None:
        """Create isolated installed and packaged rule paths for each case."""
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        root = Path(self.temporary.name)
        self.packaged = root / "packaged"
        self.packaged.mkdir()
        self.installed = root / "installed"
        self.installed.mkdir()
        self.legacy = self.installed / "rules.json"
        self.target = self.installed / "rules.d"
        self.write_json(self.packaged / "common.json", {
            "event_id_prefix": "secauth",
            "sources": [{"id": "auth", "format": "auth"}, {"id": "kernel", "format": "kernel"}],
        })
        self.write_json(self.packaged / "authentication.json", {
            "rules": [{"id": "pam", "pattern": "default"}, {"id": "new", "pattern": "new"}],
        })
        self.write_json(self.packaged / "docker-audit.json", {
            "rules": [{"id": "container", "pattern": "new"}],
        })

    @staticmethod
    def write_json(path: Path, value: dict) -> None:
        """Write one rule fixture without depending on installed services."""
        path.write_text(json.dumps(value), encoding="utf-8")

    def migrate(self) -> None:
        """Invoke the same helper path used before postinst copies configs."""
        subprocess.run(
            ["python3", str(SCRIPT), str(self.legacy), str(self.packaged), str(self.target)],
            check=True,
        )

    def test_preserves_local_values_and_new_packaged_rules(self) -> None:
        """An old custom rule keeps its value while new subsystem rules appear."""
        self.write_json(self.legacy, {
            "event_id_prefix": "custom",
            "sources": [{"id": "auth", "format": "auth"}],
            "rules": [{"id": "pam", "pattern": "custom"}, {"id": "local", "pattern": "mine"}],
        })
        self.migrate()
        actual = {
            path.name: json.loads(path.read_text(encoding="utf-8"))
            for path in self.target.glob("*.json")
        }
        expected = {
            "common.json": {
                "event_id_prefix": "custom",
                "sources": [{"id": "auth", "format": "auth"}, {"id": "kernel", "format": "kernel"}],
            },
            "authentication.json": {
                "rules": [{"id": "pam", "pattern": "custom"}, {"id": "new", "pattern": "new"}],
            },
            "docker-audit.json": {"rules": [{"id": "container", "pattern": "new"}]},
            "local.json": {"rules": [{"id": "local", "pattern": "mine"}]},
        }
        self.assertEqual(actual, expected)

    def test_archives_replaced_monolith(self) -> None:
        """A successful migration leaves the old rules available for review."""
        self.write_json(self.legacy, {"event_id_prefix": "custom"})
        self.migrate()
        self.assertTrue(self.installed.joinpath("rules.json.pre-dropins").is_file())

    def test_retires_removed_file_source(self) -> None:
        """The removed rsyslog_auth source cannot enter the socket rules."""
        self.write_json(self.legacy, {"sources": [{"id": "auth", "format": "rsyslog_auth"}]})
        self.migrate()
        self.assertEqual(
            (self.target.exists(), self.installed.joinpath("rules.json.pre-rsyslog-socket").is_file()),
            (False, True),
        )

    def test_repeat_migration_keeps_installed_dropins(self) -> None:
        """A later package run leaves a previously customized drop-in alone."""
        self.write_json(self.legacy, {"event_id_prefix": "custom"})
        self.migrate()
        self.write_json(self.target / "common.json", {"event_id_prefix": "operator"})
        self.migrate()
        self.assertEqual(
            json.loads((self.target / "common.json").read_text(encoding="utf-8")),
            {"event_id_prefix": "operator"},
        )


if __name__ == "__main__":
    unittest.main()
