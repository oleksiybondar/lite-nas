"""Test the host helper's unit-file operation boundary."""

import importlib.util
import subprocess
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).parents[1] / "helpers" / "systemd-unit-file-control.py"
SPEC = importlib.util.spec_from_file_location("systemd_unit_file_control", SCRIPT)
assert SPEC is not None and SPEC.loader is not None
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class SystemdUnitFileControlTest(unittest.TestCase):
    """Ensure only authenticated enable and disable operations reach systemctl."""

    def setUp(self) -> None:
        """Record helper command invocations without touching host systemd."""
        self.commands = []
        self.temporary_directory = tempfile.TemporaryDirectory()
        self.config_path = Path(self.temporary_directory.name) / "service-watchdog.conf"
        self.original_config = (
            "[watchdog]\nunits=ssh.service\n\n"
            "[unit.ssh.service]\nexpected_state=running\nexpected_enablement=enabled\nrecover=true\ncritical=true\n"
        ).encode()
        self.config_path.write_bytes(self.original_config)

    def tearDown(self) -> None:
        """Remove only the temporary configuration created by this fixture."""
        self.temporary_directory.cleanup()

    def run_command(self, command, **kwargs):
        """Record one fixed command and simulate successful systemctl execution."""
        self.commands.append((command, kwargs))
        return subprocess.CompletedProcess(command, 0)

    def test_authorized_enable_uses_fixed_systemctl_arguments(self) -> None:
        """A manager peer can enable one validated system service."""
        MODULE.process_request(
            b'{"action":"enable","unit":"ssh.service"}\n', 1001, 1001, self.run_command
        )
        self.assertEqual(self.commands[0][0], ["/usr/bin/systemctl", "--system", "enable", "--", "ssh.service"])

    def test_unmatched_peer_cannot_run_systemctl(self) -> None:
        """Only the mapped Services Manager UID can invoke the helper."""
        MODULE.process_request(
            b'{"action":"disable","unit":"ssh.service"}\n', 1002, 1001, self.run_command
        )
        self.assertEqual(self.commands, [])

    def test_mask_operation_is_rejected(self) -> None:
        """Operations broader than enable and disable are rejected."""
        response = MODULE.process_request(
            b'{"action":"mask","unit":"ssh.service"}\n', 1001, 1001, self.run_command
        )
        self.assertEqual(response, b'{"completed":false}')

    def test_option_shaped_unit_is_rejected(self) -> None:
        """An option-shaped unit cannot be forwarded to systemctl."""
        MODULE.process_request(
            b'{"action":"enable","unit":"--host=evil.service"}\n', 1001, 1001, self.run_command
        )
        self.assertEqual(self.commands, [])

    def test_systemctl_failure_returns_failure(self) -> None:
        """A failed host operation is not reported as completed."""
        self.run_command = lambda command, **kwargs: subprocess.CompletedProcess(command, 1)
        response = MODULE.process_request(
            b'{"action":"disable","unit":"ssh.service"}\n', 1001, 1001, self.run_command
        )
        self.assertEqual(response, b'{"completed":false}')

    def test_watchdog_get_returns_persisted_target(self) -> None:
        """The host helper returns persisted runtime and recovery policy."""
        response = MODULE.process_request(
            b'{"action":"watchdog-get"}\n', 1001, 1001, self.run_command, self.config_path
        )
        self.assertEqual(
            response,
            b'{"completed":true,"targets":[{"unit":"ssh.service","desired_state":"running","expected_enablement":"enabled","recover":true}]}',
        )

    def test_watchdog_update_persists_and_restarts(self) -> None:
        """A valid full replacement persists policy and restarts Watchdog."""
        payload = (
            b'{"action":"watchdog-update","targets":[{"unit":"ssh.service",'
            b'"desired_state":"stopped","expected_enablement":"enabled","recover":false}]}\n'
        )
        response = MODULE.process_request(
            payload, 1001, 1001, self.run_command, self.config_path
        )
        parser = MODULE.configparser.ConfigParser(interpolation=None)
        parser.read(self.config_path)
        self.assertEqual(
            (
                response,
                parser.get("unit.ssh.service", "expected_state"),
                parser.getboolean("unit.ssh.service", "recover"),
                parser.getboolean("unit.ssh.service", "critical"),
                self.commands[0][0],
            ),
            (
                b'{"completed":true}',
                "stopped",
                False,
                True,
                ["/usr/bin/systemctl", "--system", "restart", "--", "lite-nas-service-watchdog.service"],
            ),
        )

    def test_watchdog_restart_failure_restores_original_config(self) -> None:
        """A failed Watchdog restart restores the exact prior configuration."""
        results = [1, 0]

        def fail_first_restart(command, **kwargs):
            self.commands.append((command, kwargs))
            return subprocess.CompletedProcess(command, results.pop(0))

        payload = (
            b'{"action":"watchdog-update","targets":[{"unit":"ssh.service",'
            b'"desired_state":"stopped","expected_enablement":"enabled","recover":false}]}\n'
        )
        response = MODULE.process_request(
            payload, 1001, 1001, fail_first_restart, self.config_path
        )
        self.assertEqual((response, self.config_path.read_bytes()), (b'{"completed":false}', self.original_config))

    def test_watchdog_update_rejects_duplicate_targets(self) -> None:
        """Duplicate unit policies never reach the host restart command."""
        payload = (
            b'{"action":"watchdog-update","targets":['
            b'{"unit":"ssh.service","desired_state":"running","recover":false},'
            b'{"unit":"ssh.service","desired_state":"stopped","recover":false}]}\n'
        )
        response = MODULE.process_request(
            payload, 1001, 1001, self.run_command, self.config_path
        )
        self.assertEqual((response, self.commands), (b'{"completed":false}', []))


if __name__ == "__main__":
    unittest.main()
