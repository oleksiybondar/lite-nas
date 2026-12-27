"""Installed automatic Security Automation effect checks on an enrolled host."""

import re
import shlex
import time

import pytest
from constants import (
    SECURITY_LOGGING_MANAGER_CLI_BINARY,
    SECURITY_LOGGING_MANAGER_LOGIN,
    SECURITY_LOGGING_MANAGER_PASSWORD,
    TEST_SUDO_LOGIN,
    TEST_SUDO_PASSWORD,
)
from fixtures.api_client import RedactTestPassword
from fixtures.security_automation import (
    execute_alert_command,
    new_alert_id,
    publish_https_alert,
    publish_scan_alert,
    run_automation_cli,
    wait_for_ufw_source,
)
from hyperiontf import CLIClient, expect

pytestmark = [pytest.mark.cli, pytest.mark.SecurityAutomation]
SSH_TERMINATION_TIMEOUT = 45


SCAN_RULE = "network_scan_sequence"


@pytest.mark.NetworkSecurity
def test_scan_sequence_automatically_blocks_source_in_ufw(
    security_cli_client: CLIClient,
    testadmin_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Verify an ordered pair of synthetic alerts produces an owned host UFW deny.

    Preparation: An enrolled system has active UFW and a verified ingress device.
    Action: Publish horizontal and vertical observations through the logging CLI.
    Expected result: The running firewall denies all traffic from the test IP.
    """
    publish_scan_alert(
        security_cli_client, source_ip_cleanup, new_alert_id("secnet"), horizontal=True
    )
    publish_scan_alert(
        security_cli_client, source_ip_cleanup, new_alert_id("secnet"), horizontal=False
    )
    expect(wait_for_ufw_source(testadmin_cli_client, source_ip_cleanup, True, scan=True)).to_be(
        True
    )


@pytest.mark.NetworkSecurity
def test_direct_https_alert_blocks_only_the_test_source(
    security_cli_client: CLIClient,
    testadmin_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Verify a verified HTTPS observation produces an owned host UFW deny.

    Preparation: An enrolled system has active UFW and a verified ingress device.
    Action: Publish a synthetic direct HTTPS observation for an unused account.
    Expected result: The running firewall denies HTTPS from the test IP.
    """
    publish_https_alert(security_cli_client, source_ip_cleanup)
    expect(wait_for_ufw_source(testadmin_cli_client, source_ip_cleanup, True)).to_be(True)


@pytest.mark.NetworkSecurity
def test_cooldown_reset_discards_only_pending_scan_sequence(
    security_cli_client: CLIClient,
    testadmin_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Verify a reset prevents the second scan step from applying a host UFW deny.

    Preparation: Publish the first scan observation for a reserved test IP.
    Action: Reset the detector key through the CLI and publish the second step.
    Expected result: The running firewall acquires no deny for the test IP.
    """
    login, password = SECURITY_LOGGING_MANAGER_LOGIN, SECURITY_LOGGING_MANAGER_PASSWORD
    publish_scan_alert(
        security_cli_client, source_ip_cleanup, new_alert_id("secnet"), horizontal=True
    )
    deadline = time.monotonic() + 15
    while True:
        response = run_automation_cli(
            security_cli_client, login, password, "cooldown-reset", SCAN_RULE, source_ip_cleanup
        )
        if (response or {}).get("outcome") == "detection state reset for key":
            break
        if time.monotonic() >= deadline:
            pytest.fail("the detector did not report clearing the first scan step")
        time.sleep(0.25)

    publish_scan_alert(
        security_cli_client, source_ip_cleanup, new_alert_id("secnet"), horizontal=False
    )
    expect(wait_for_ufw_source(testadmin_cli_client, source_ip_cleanup, True, scan=True)).to_be(
        False
    )


@pytest.mark.Auth
@pytest.mark.usefixtures("enrolled_automation")
@pytest.mark.parametrize(
    "ssh_session",
    [pytest.param(False, id="local-login"), pytest.param(True, marks=pytest.mark.SSH, id="ssh")],
)
def test_repeated_sudo_denial_terminates_the_attributed_session(
    testsudo_cli_client: CLIClient, security_cli_client: CLIClient, ssh_session: bool
) -> None:
    """Verify three attributed synthetic alerts terminate only the test login session.

    Preparation: A restricted test account has a loginctl-attributed terminal.
    Action: Publish three sudo-policy alerts naming the session account and TTY.
    Expected result: The test terminal's login ends before its sleep completes.
    """
    if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*", TEST_SUDO_LOGIN):
        raise ValueError
    terminal_command = (
        'tty; printf LogindTTY=; loginctl show-session "$XDG_SESSION_ID" '
        "-p TTY --value; printf %s auto; printf %s mation-ready; sleep 180"
    )
    redactor = RedactTestPassword(TEST_SUDO_PASSWORD)
    testsudo_cli_client.logger.addFilter(redactor)
    try:
        if ssh_session:
            testsudo_cli_client.exec_interactive(
                "/usr/bin/ssh -tt -F /dev/null -o PreferredAuthentications=password "
                "-o PubkeyAuthentication=no -o NumberOfPasswordPrompts=1 "
                "-o UserKnownHostsFile=/dev/null -o StrictHostKeyChecking=no "
                f"-o ConnectTimeout=5 {TEST_SUDO_LOGIN}@localhost {shlex.quote(terminal_command)}"
            )
            testsudo_cli_client.wait("'s password:", timeout=10)
            testsudo_cli_client.send_keys(TEST_SUDO_PASSWORD)
        else:
            testsudo_cli_client.exec_interactive(terminal_command)
        testsudo_cli_client.wait("automation-ready", timeout=10)
        tty = re.search(r"/dev/(pts/[0-9]+)", testsudo_cli_client.output)
        if tty is None:
            pytest.fail("the test login did not report its allocated TTY")
        attributed = re.search(
            r"LogindTTY=(?:/dev/)?(pts/[0-9]+)$", str(testsudo_cli_client.output), re.MULTILINE
        )
        if attributed is None or attributed.group(1) != tty.group(1):
            testsudo_cli_client.send_keys("\x03")
            testsudo_cli_client.wait(timeout=10)
            pytest.skip("logind does not attribute this test terminal on the host")
        for _ in range(3):
            execute_alert_command(
                security_cli_client,
                SECURITY_LOGGING_MANAGER_CLI_BINARY,
                "createEvent",
                {
                    "event_id": new_alert_id("secpriv"),
                    "category": "privilege_escalation",
                    "source": "log-analysis",
                    "severity": "warning",
                    "message": (
                        "Security rule triggered: sudo_policy_violation "
                        f"for account {TEST_SUDO_LOGIN} tty {tty.group(1)}"
                    ),
                    "email": False,
                },
            )
        testsudo_cli_client.wait(timeout=SSH_TERMINATION_TIMEOUT)
        expect(testsudo_cli_client.exit_code).not_to_be(0)
    finally:
        testsudo_cli_client.logger.removeFilter(redactor)
