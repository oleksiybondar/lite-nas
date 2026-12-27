"""Installed Security Automation CLI and host-effect test support."""

import json
import os
import re
import secrets
import shlex
import time
from collections.abc import Generator
from pathlib import PurePosixPath
from typing import Any
from uuid import uuid4

import pytest
from constants import (
    SECURITY_AUTOMATION_CLI_BINARY,
    SECURITY_LOGGING_MANAGER_CLI_BINARY,
    SECURITY_LOGGING_MANAGER_LOGIN,
    SECURITY_LOGGING_MANAGER_PASSWORD,
)
from fixtures.api_client import RedactTestPassword
from fixtures.logging_manager_cli import output_to_json
from hyperiontf import CLIClient


def ufw_has_source_block(client: CLIClient, address: str, *, scan: bool = False) -> bool:
    """Identify an automation-owned DENY on a named interface for one test IP."""
    if not re.fullmatch(r"198\.18\.[0-9]{1,3}\.[0-9]{1,3}", address):
        raise ValueError
    client.execute("sudo -n /usr/sbin/ufw status numbered", timeout=15)
    client.assert_exit_code(0)
    if "Status: active" not in client.output:
        pytest.fail("UFW must be active to verify automation effects")
    target = "Anywhere" if scan else "443/tcp"
    return any(
        f"{target} on " in line
        and "# lite-nas-security-automation-" in line
        and "DENY" in line
        and re.search(rf"(?<![0-9.]){re.escape(address)}(?![0-9.])", line)
        for line in client.output.splitlines()
    )


def wait_for_ufw_source(
    client: CLIClient, address: str, blocked: bool, *, scan: bool = False
) -> bool:
    """Poll the real firewall until the requested test-source state is visible."""
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if ufw_has_source_block(client, address, scan=scan) == blocked:
            return True
        time.sleep(0.5)
    return False


def automation_command(*args: str) -> str:
    """Quote the installed CLI and validated test-owned operands for the shell."""
    binary = PurePosixPath(SECURITY_AUTOMATION_CLI_BINARY)
    if not binary.is_absolute() or not re.fullmatch(r"/[A-Za-z0-9_./-]+", str(binary)):
        raise ValueError
    return shlex.join([str(binary), *args])


def run_automation_cli(
    client: CLIClient,
    login: str,
    password: str,
    *args: str,
    expect_success: bool = True,
) -> dict[str, Any] | None:
    """Authenticate for one command and return its JSON result when successful."""
    redactor = RedactTestPassword(password)
    client.logger.addFilter(redactor)
    try:
        client.exec_interactive(automation_command(*args))
        client.wait("Username:", timeout=10)
        client.send_keys(login)
        client.wait("Password:", timeout=10)
        client.send_keys(password)
        client.wait(timeout=30)
        if not expect_success:
            return None
        client.assert_exit_code(0)
        result = output_to_json(client)
        if isinstance(result, dict):
            return result
        pytest.fail("automation CLI returned no JSON object")
    finally:
        client.logger.removeFilter(redactor)


@pytest.fixture
def enrolled_automation() -> None:
    """Require an explicitly enrolled effect-capable dedicated test installation."""
    if os.environ.get("LITENAS_AUTOMATION_ENROLLMENT") != "1":
        pytest.skip("set LITENAS_AUTOMATION_ENROLLMENT=1 on an enrolled dedicated test host")


@pytest.fixture
def automation_security_identity() -> tuple[str, str]:
    """Supply the installed security operator's interactive CLI credentials."""
    return SECURITY_LOGGING_MANAGER_LOGIN, SECURITY_LOGGING_MANAGER_PASSWORD


@pytest.fixture
def source_ip_cleanup(
    request: pytest.FixtureRequest,
    security_cli_client: CLIClient,
    automation_security_identity: tuple[str, str],
    testadmin_cli_client: CLIClient,
) -> Generator[str, None, None]:
    """Restore only the test source's automation incident after effect checks."""
    request.getfixturevalue("enrolled_automation")
    source_ip = f"198.18.{secrets.randbelow(254) + 1}.{secrets.randbelow(254) + 1}"
    for scan in (False, True):
        if ufw_has_source_block(testadmin_cli_client, source_ip, scan=scan):
            pytest.fail(f"test source {source_ip} already has an automation-owned UFW rule")
    yield source_ip
    login, password = automation_security_identity
    normalize_test_target(security_cli_client, login, password, source_ip)
    for scan in (False, True):
        if not wait_for_ufw_source(testadmin_cli_client, source_ip, False, scan=scan):
            pytest.fail("automation test source remained blocked after cleanup")


def normalize_test_target(client: CLIClient, login: str, password: str, target: str) -> None:
    """Ask the authenticated CLI to normalize incidents for an exact test target."""
    active = run_automation_cli(client, login, password, "active")
    for item in (active or {}).get("items", []):
        if isinstance(item, dict) and item.get("target") == target:
            incident_id = item.get("incident_id")
            if isinstance(incident_id, str) and re.fullmatch(r"[A-Za-z0-9]{1,64}", incident_id):
                run_automation_cli(client, login, password, "force-normalize", incident_id)


def publish_scan_alert(client: CLIClient, address: str, event_id: str, *, horizontal: bool) -> None:
    """Publish a synthetic detector input through the authenticated logging CLI."""
    if horizontal:
        category = "horizontal_scan"
        message = f"Blocked TCP horizontal scan from {address} on port 443: synthetic observation"
    else:
        category = "port_scan"
        message = f"Blocked TCP port scan from {address} to 198.18.254.1: synthetic observation"
    execute_alert_command(
        client,
        SECURITY_LOGGING_MANAGER_CLI_BINARY,
        "createEvent",
        {
            "event_id": event_id,
            "category": category,
            "severity": "warning",
            "source": "network-security",
            "message": message,
            "email": False,
        },
    )


def publish_https_alert(client: CLIClient, address: str, account: str | None = None) -> str:
    """Publish a direct HTTPS security event for a test-owned identity."""
    account = account or f"testauto{uuid4().hex[:12]}"
    execute_alert_command(
        client,
        SECURITY_LOGGING_MANAGER_CLI_BINARY,
        "createEvent",
        {
            "event_id": new_alert_id("secweb"),
            "category": "password_guessing",
            "source": "log-analysis",
            "severity": "critical",
            "message": (
                "Security rule triggered: pam_web_api_password_guessing via Web/API "
                f"for account {account} from {address}"
            ),
            "email": False,
        },
    )
    return account


def new_alert_id(prefix: str) -> str:
    """Allocate a numeric sequence in the Logging Manager event ID format."""
    return f"{prefix.rstrip('_')}_{secrets.randbelow(90_000_000) + 10_000_000}"


def execute_alert_command(
    client: CLIClient, binary: str, command: str, payload: dict[str, object]
) -> None:
    """Submit one structured event mutation to an installed Logging Manager CLI."""
    client.execute(shlex.join([binary, "--cmd", command, "--data", json.dumps(payload)]))
    client.assert_exit_code(0)
