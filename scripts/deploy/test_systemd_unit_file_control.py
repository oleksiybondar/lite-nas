"""Test the host helper's unit-file operation boundary."""

import importlib.util
import subprocess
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


if __name__ == "__main__":
    unittest.main()
