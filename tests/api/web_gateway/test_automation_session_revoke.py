"""Installed browser-session revocation from synthetic direct HTTPS evidence."""

import json
import subprocess
import time
from http import HTTPStatus
from pathlib import Path

import pytest
from api.file_service.conftest import ACCESS_COOKIE, LOGIN_ENDPOINT
from constants import CREDENTIALS
from fixtures.api_client import SESSION_COOKIE_FILTER, RedactTestPassword
from fixtures.security_automation import publish_https_alert
from hyperiontf import CLIClient, RESTClient, expect

pytestmark = [pytest.mark.api, pytest.mark.SecurityAutomation, pytest.mark.WebGateway]
LOCAL_GATEWAY = "http://127.0.0.1:9090"
REFRESH_COOKIE = "lite-nas-rt"
REFRESH_ENDPOINT = "/api/auth/refresh"


def physical_ipv4() -> str:
    """Find an IPv4 listener address assigned to a host-backed interface."""
    result = subprocess.run(
        ["/usr/sbin/ip", "-j", "-4", "address", "show", "scope", "global"],
        check=True,
        capture_output=True,
        text=True,
    )
    for interface in json.loads(result.stdout):
        device = (Path("/sys/class/net") / interface["ifname"] / "device").resolve()
        if not device.is_relative_to("/sys/devices") or device.is_relative_to(
            "/sys/devices/virtual"
        ):
            continue
        for address in interface["addr_info"]:
            return str(address["local"])
    pytest.skip("direct-ingress simulation requires a physical IPv4 address")


def wait_for_revocation(client: RESTClient, cookie: str, account: str, address: str) -> bool:
    """Wait for the independent security audit to report the completed Auth call."""
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        response = client.get(
            path="/api/alerts/security?page=1&size=100",
            cookies={ACCESS_COOKIE: cookie},
        )
        if response.status != HTTPStatus.OK:
            pytest.fail(f"security alert list returned HTTP {response.status}")
        for event in response.body.get("data", {}).get("items", []):
            message = str(event.get("Message", ""))
            if (
                event.get("Source") == "security-automation"
                and f"account {account} from {address};" in message
                and "Auth revoked 1 matching web sessions" in message
            ):
                return True
        time.sleep(0.5)
    return False


def test_direct_https_detection_revokes_a_matching_browser_session(
    api_client: RESTClient,
    security_cookie: str,
    security_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Verify a live test browser cannot refresh after the automation revokes it.

    Preparation: A local Gateway session simulates verified direct HTTPS ingress.
    Action: Publish matching account and source evidence through the logging CLI.
    Expected result: The previously valid refresh cookie returns HTTP 401.
    """
    gateway = RESTClient(url=LOCAL_GATEWAY, accept_errors=True)
    redactor = RedactTestPassword(CREDENTIALS["password"])
    if SESSION_COOKIE_FILTER not in gateway.logger.filters:
        gateway.logger.addFilter(SESSION_COOKIE_FILTER)
    gateway.logger.addFilter(redactor)
    headers = {
        "X-LiteNAS-Ingress": "direct-https",
        "X-Real-IP": source_ip_cleanup,
        "X-LiteNAS-Local-IP": physical_ipv4(),
    }
    try:
        # The host-local listener allows tests to supply Nginx's observed ingress fields.
        login = gateway.post(path=LOGIN_ENDPOINT, payload=CREDENTIALS, headers=headers)
    finally:
        gateway.logger.removeFilter(redactor)
    if login.status != HTTPStatus.OK or REFRESH_COOKIE not in login.cookies:
        pytest.fail(f"test browser login did not issue a refresh cookie: HTTP {login.status}")
    refresh = str(login.cookies[REFRESH_COOKIE])
    gateway.session.cookies.clear()
    try:
        # The gateway requires a JSON object even for refresh and logout.
        validated = gateway.session.post(
            f"{LOCAL_GATEWAY}{REFRESH_ENDPOINT}",
            json={},
            headers=headers,
            cookies={REFRESH_COOKIE: refresh},
            timeout=10,
        )
        if validated.status_code != HTTPStatus.OK or REFRESH_COOKIE not in validated.cookies:
            pytest.fail(
                f"test browser session could not refresh before revocation: {validated.status_code}"
            )
        refresh = str(validated.cookies[REFRESH_COOKIE])
        gateway.session.cookies.clear()
        account = publish_https_alert(security_cli_client, source_ip_cleanup, CREDENTIALS["login"])
        if not wait_for_revocation(api_client, security_cookie, account, source_ip_cleanup):
            pytest.fail("the matching browser session was not reported revoked")
        denied = gateway.session.post(
            f"{LOCAL_GATEWAY}{REFRESH_ENDPOINT}",
            json={},
            headers=headers,
            cookies={REFRESH_COOKIE: refresh},
            timeout=10,
        )
        expect(denied.status_code).to_be(HTTPStatus.UNAUTHORIZED)
    finally:
        gateway.session.post(
            f"{LOCAL_GATEWAY}/api/auth/logout",
            json={},
            headers=headers,
            cookies={REFRESH_COOKIE: refresh},
            timeout=10,
        )
        gateway.session.cookies.clear()
