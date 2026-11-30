"""Test the packaged systemd Polkit policy boundaries."""

import unittest
from pathlib import Path


REPOSITORY_ROOT = Path(__file__).parents[2]
POLKIT_RULE = REPOSITORY_ROOT / "configs/etc/polkit-1/rules.d/60-lite-nas-systemd-control.rules"


class SystemdPolkitRulesTest(unittest.TestCase):
    """Keep host systemd permissions scoped to the two service identities."""

    def setUp(self) -> None:
        """Load the packaged rule without executing it."""
        self.rule = POLKIT_RULE.read_text(encoding="utf-8")

    def test_manager_runtime_policy_allows_start_stop_and_restart(self) -> None:
        """Manager runtime authorization lists the supported unit control verbs."""
        self.assertIn('["start", "stop", "restart"]', self.rule)

    def test_manager_has_explicit_unit_file_management_grant(self) -> None:
        """The broad systemd unit-file action is granted only to the manager account."""
        expected = (
            'if (subject.user === "lite-nas-services-manager" &&\n'
            '        action.id === "org.freedesktop.systemd1.manage-unit-files") {\n'
            "        return polkit.Result.YES;\n"
            "    }"
        )
        self.assertIn(expected, self.rule)

    def test_watchdog_does_not_receive_unit_file_management_grant(self) -> None:
        """Watchdog retains only its separately scoped runtime unit permission."""
        watchdog_rule = self.rule.split('subject.user === "lite-nas-service-watchdog"', 1)[1]
        self.assertNotIn("manage-unit-files", watchdog_rule)

    def test_manager_policy_restricts_unit_names_to_service_units(self) -> None:
        """Manager authorization validates service-unit names."""
        self.assertIn(r"@:\\-]*\.service$/", self.rule)

    def test_watchdog_policy_does_not_embed_a_fixed_unit_allowlist(self) -> None:
        """Production Watchdog config can add recoverable units without rule edits."""
        self.assertNotIn("recoverableUnits", self.rule)

    def test_watchdog_policy_limits_authorized_verbs(self) -> None:
        """Watchdog authorization applies only to systemd start and stop operations."""
        watchdog_rule = self.rule.split('subject.user === "lite-nas-service-watchdog"', 1)[1]
        self.assertIn('["start", "stop"].indexOf(action.lookup("verb")) !== -1', watchdog_rule)

    def test_watchdog_policy_checks_service_unit_names(self) -> None:
        """Watchdog authorization requires a syntactically valid service unit."""
        watchdog_rule = self.rule.split('subject.user === "lite-nas-service-watchdog"', 1)[1]
        self.assertIn("serviceUnitPattern.test(watchdogUnit)", watchdog_rule)


if __name__ == "__main__":
    unittest.main()
