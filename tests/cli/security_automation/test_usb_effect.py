"""Installed USBGuard automation tests for an explicitly reserved device."""

import os
import re
import time

import pytest
from constants import (
    SECURITY_LOGGING_MANAGER_CLI_BINARY,
    SECURITY_LOGGING_MANAGER_LOGIN,
    SECURITY_LOGGING_MANAGER_PASSWORD,
)
from fixtures.security_automation import execute_alert_command, new_alert_id, normalize_test_target
from hyperiontf import CLIClient, expect

TEST_PORT = os.environ.get("LITENAS_AUTOMATION_USB_PORT", "")
TEST_PRODUCT = os.environ.get("LITENAS_AUTOMATION_USB_PRODUCT", "")
TEST_HASH = os.environ.get("LITENAS_AUTOMATION_USB_HASH", "")
pytestmark = [
    pytest.mark.cli,
    pytest.mark.SecurityAutomation,
    pytest.mark.USBManager,
    pytest.mark.skipif(
        not (TEST_PORT and TEST_PRODUCT and TEST_HASH),
        reason="an expendable USB test device must be enrolled by port, product, and hash",
    ),
]


def usb_policy(client: CLIClient) -> str:
    """Read the exact enrolled device's live USBGuard policy."""
    client.execute("sudo -n /usr/bin/usbguard list-devices", timeout=15)
    client.assert_exit_code(0)
    product = re.escape(TEST_PRODUCT)
    device_hash = re.escape(TEST_HASH)
    port = re.escape(TEST_PORT)
    pattern = (
        rf"^\d+: (allow|block|reject) id {product} .* " rf'hash "{device_hash}".* via-port "{port}"'
    )
    matches = re.findall(pattern, str(client.output), re.MULTILINE)
    if len(matches) != 1:
        pytest.fail("the enrolled USB device was not uniquely present in USBGuard")
    return str(matches[0])


def wait_for_usb_policy(client: CLIClient, policy: str) -> bool:
    """Poll the real USBGuard policy for the enrolled device."""
    deadline = time.monotonic() + 40
    while time.monotonic() < deadline:
        if usb_policy(client) == policy:
            return True
        time.sleep(0.5)
    return False


def test_repeated_usb_alert_changes_live_device_policy(
    security_cli_client: CLIClient, testadmin_cli_client: CLIClient
) -> None:
    """Verify repeated synthetic USB alerts make the reserved device blocked.

    Preparation: A dedicated host has the enrolled expendable device allowed.
    Action: Publish two connection observations for its exact port and product.
    Expected result: USBGuard reports the device is blocked.
    """
    if usb_policy(testadmin_cli_client) != "allow":
        pytest.fail("USBGuard must initially allow the enrolled test device")
    try:
        for _ in range(2):
            execute_alert_command(
                security_cli_client,
                SECURITY_LOGGING_MANAGER_CLI_BINARY,
                "createEvent",
                {
                    "event_id": new_alert_id("secusb"),
                    "category": "usb_device",
                    "source": "log-analysis",
                    "severity": "warning",
                    "message": (
                        "Security rule triggered: usb_device_connected device "
                        f"{TEST_PORT} {TEST_PRODUCT}"
                    ),
                    "email": False,
                },
            )
        expect(wait_for_usb_policy(testadmin_cli_client, "block")).to_be(True)
    finally:
        normalize_test_target(
            security_cli_client,
            SECURITY_LOGGING_MANAGER_LOGIN,
            SECURITY_LOGGING_MANAGER_PASSWORD,
            f"{TEST_PORT} {TEST_PRODUCT}",
        )
        if not wait_for_usb_policy(testadmin_cli_client, "allow"):
            pytest.fail("CLI normalization did not restore the USBGuard allow policy")
