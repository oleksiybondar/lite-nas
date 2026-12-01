"""Packaged Security Automation detector cases driven by synthetic logging events."""

import time
from dataclasses import dataclass
from http import HTTPStatus
from uuid import uuid4

import pytest
from api.file_service.conftest import ACCESS_COOKIE
from constants import SECURITY_LOGGING_MANAGER_CLI_BINARY, SYSTEM_LOGGING_MANAGER_CLI_BINARY
from fixtures.security_automation import execute_alert_command, new_alert_id
from hyperiontf import CLIClient, RESTClient, expect

pytestmark = [pytest.mark.api, pytest.mark.SecurityAutomation, pytest.mark.WebGateway]
RULES_PATH = "/api/security/automations/rules"


@dataclass(frozen=True)
class Alert:
    """Describe one packaged selector's input from the appropriate logging manager."""

    prefix: str
    category: str
    message: str
    source: str = "log-analysis"
    system: bool = False


@dataclass(frozen=True)
class Detector:
    """Pair a configured detector with the events and outcome that identify its match."""

    rule_id: str
    outcome: str
    alerts: tuple[Alert, ...]


SSH_PROBE = Alert(
    "secssh", "password_guessing", "Security rule triggered: ssh_preauth_probing from {ip}"
)
NET_ALERT = Alert("secnet", "test_network", "Test network observation from {ip}")
PRIVILEGE_ALERT = Alert(
    "secpriv", "privilege_escalation", "Test privilege observation for account {account}"
)

DETECTORS = [
    pytest.param(
        Detector(
            "ssh_brute_force",
            "detected {ip}; automatic action not enrolled",
            (SSH_PROBE,),
        ),
        id="ssh-brute-force",
    ),
    pytest.param(
        Detector(
            "account_enumeration",
            "detected {ip}; automatic action not enrolled",
            (SSH_PROBE,) * 5,
        ),
        id="account-enumeration",
    ),
    pytest.param(
        Detector(
            "recon_then_ssh",
            "detected {ip}; automatic action not enrolled",
            (NET_ALERT, SSH_PROBE),
        ),
        id="recon-then-ssh",
    ),
    pytest.param(
        Detector(
            "network_reconnaissance",
            "detected {ip}; automatic action not enrolled",
            (NET_ALERT, NET_ALERT),
        ),
        id="network-reconnaissance",
    ),
    pytest.param(
        Detector(
            "account_under_attack",
            "alert-only match for {account}",
            (
                Alert(
                    "secauth",
                    "password_guessing",
                    "Security rule triggered: pam_password_guessing for account {account}",
                ),
                Alert(
                    "secauth",
                    "account_lockout",
                    "Security rule triggered: pam_account_lockout for account {account}",
                ),
            ),
        ),
        id="account-under-attack",
    ),
    pytest.param(
        Detector(
            "ssh_probe_then_root_login",
            "correlation alert submitted for {ip}",
            (
                SSH_PROBE,
                Alert(
                    "secssh",
                    "privilege_escalation",
                    "Security rule triggered: ssh_root_login from {ip}",
                ),
            ),
        ),
        id="ssh-probe-then-root-login",
    ),
    pytest.param(
        Detector(
            "ssh_privilege_probing",
            "alert-only match for {account}",
            (
                Alert("secssh", "test_ssh", "Test SSH observation for account {account}"),
                PRIVILEGE_ALERT,
            ),
        ),
        id="ssh-privilege-probing",
    ),
    pytest.param(
        Detector(
            "file_access_denial",
            "alert-only match for {account}",
            (Alert("secfile", "test_file", "Test denied access for account {account}"),),
        ),
        id="file-access-denial",
    ),
    pytest.param(
        Detector(
            "sudo_denial_then_group_addition",
            "correlation alert submitted for {account}",
            (
                Alert(
                    "secpriv",
                    "privilege_escalation",
                    "Security rule triggered: repeated_sudo_policy_violation for account {account}",
                ),
                Alert(
                    "secpriv",
                    "privilege_escalation",
                    "Security rule triggered: privileged_group_membership for account {account}",
                ),
            ),
        ),
        id="sudo-denial-then-group-addition",
    ),
    pytest.param(
        Detector(
            "privilege_persistence",
            "alert-only match for {account}",
            (PRIVILEGE_ALERT, Alert("secacct", "test_account", "Test account {account}")),
        ),
        id="privilege-persistence",
    ),
    pytest.param(
        Detector(
            "service_recovery_failure",
            "alert-only match for {unit}",
            (
                Alert(
                    "sywdg_",
                    "Service runtime state",
                    "Runtime state mismatch for {unit}: observed inactive",
                    "service-watchdog",
                ),
                Alert(
                    "syssvc_",
                    "Service availability",
                    "Service unavailable: {unit} (test observation)",
                    "system-service-monitor",
                    system=True,
                ),
            ),
        ),
        id="service-recovery-failure",
    ),
]


def automation_rules(api_client: RESTClient, security_cookie: str) -> list[dict[str, object]]:
    """Read the live automation rule inventory through the security API."""
    response = api_client.get(path=RULES_PATH, cookies={ACCESS_COOKIE: security_cookie})
    if response.status != HTTPStatus.OK:
        pytest.fail(f"automation inventory returned HTTP {response.status}")
    return [rule for rule in response.body["data"]["rules"] if isinstance(rule, dict)]


@pytest.mark.usefixtures("enrolled_automation")
@pytest.mark.parametrize("detector", DETECTORS)
def test_packaged_detector_records_the_synthetic_match(
    api_client: RESTClient,
    security_cookie: str,
    request: pytest.FixtureRequest,
    detector: Detector,
) -> None:
    """Verify a packaged detector records one test-specific outcome.

    Preparation: A dedicated installation loads the enabled packaged rules.
    Action: Publish the detector's synthetic input in order through the logging CLI.
    Expected result: The rule inventory records the matching test correlation key.
    """
    suffix = uuid4().hex[:12]
    identity = {
        "account": f"testauto{suffix}",
        "ip": f"198.18.{int(suffix[:2], 16)}.{int(suffix[2:4], 16)}",
        "unit": f"lite-nas-test-{suffix}.service",
    }
    for alert in detector.alerts:
        publisher: CLIClient = request.getfixturevalue(
            "operator_cli_client" if alert.system else "security_cli_client"
        )
        binary = (
            SYSTEM_LOGGING_MANAGER_CLI_BINARY
            if alert.system
            else SECURITY_LOGGING_MANAGER_CLI_BINARY
        )
        execute_alert_command(
            publisher,
            binary,
            "createEvent",
            {
                "event_id": new_alert_id(alert.prefix),
                "source": alert.source,
                "category": alert.category,
                "severity": "warning",
                "message": alert.message.format(**identity),
                "email": False,
            },
        )

    expected = detector.outcome.format(**identity)
    actual = ""
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        for rule in automation_rules(api_client, security_cookie):
            if rule.get("id") == detector.rule_id:
                actual = str(rule.get("last_outcome", ""))
        if actual == expected:
            break
        time.sleep(0.5)
    expect(actual).to_be(expected)


def test_integrity_service_disruption_is_disabled_by_default(
    api_client: RESTClient, security_cookie: str
) -> None:
    """Verify the uncorrelatable integrity detector remains disabled by default.

    Preparation: The installation retains the packaged integrity rule configuration.
    Action: Read the automation rule inventory as a security operator.
    Expected result: The integrity detector is configured disabled.
    """
    rules = automation_rules(api_client, security_cookie)
    integrity = next(
        (rule for rule in rules if rule.get("id") == "integrity_service_disruption"), {}
    )
    expect(integrity.get("configured_enabled")).to_be(False)
