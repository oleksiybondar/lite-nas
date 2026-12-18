"""Installed browser-session revocation from synthetic direct HTTPS evidence."""

import json
import re
import shlex
import time
from http import HTTPStatus
from http.cookies import SimpleCookie
from pathlib import Path

import pytest
from api.file_service.conftest import ACCESS_COOKIE, LOGIN_ENDPOINT
from constants import CREDENTIALS
from fixtures.api_client import SESSION_COOKIE_FILTER
from fixtures.security_automation import publish_https_alert
from hyperiontf import CLIClient, RESTClient, expect

pytestmark = [pytest.mark.api, pytest.mark.SecurityAutomation, pytest.mark.WebGateway]
PRIVATE_GATEWAY = "http://172.30.83.4:9090"
REFRESH_COOKIE = "lite-nas-rt"
REFRESH_ENDPOINT = "/api/auth/refresh"


def gateway_request(
    client: CLIClient,
    ingress: tuple[str, str],
    path: str,
    payload: Path,
    refresh: str = "",
) -> tuple[int, str]:
    """Supply the Nginx PID and synthetic source IP as ingress metadata."""
    nginx_pid, source = ingress
    command = [
        "sudo",
        "-n",
        "/usr/bin/nsenter",
        "--net",
        "--target",
        nginx_pid,
        "--",
        "/usr/bin/curl",
        "--noproxy",
        "*",
        "--silent",
        "--show-error",
        "--max-time",
        "10",
        "--output",
        "/dev/null",
        "--dump-header",
        "-",
        "--write-out",
        "\nstatus=%{http_code}\n",
        "--header",
        "Content-Type: application/json",
        "--header",
        "X-LiteNAS-Ingress: physical-https",
        "--header",
        f"X-Real-IP: {source}",
        "--header",
        "X-LiteNAS-Local-IP: 172.30.82.2",
        "--data-binary",
        f"@{payload}",
    ]
    cookie_header = payload.with_suffix(".cookie")
    if refresh:
        cookie_header.touch(mode=0o600)
        cookie_header.write_text(f"Cookie: {REFRESH_COOKIE}={refresh}\n", encoding="utf-8")
        command.extend(("--header", f"@{cookie_header}"))
    command.extend(("--", f"{PRIVATE_GATEWAY}{path}"))
    try:
        client.execute(shlex.join(command), timeout=15)
    finally:
        cookie_header.unlink(missing_ok=True)
    client.assert_exit_code(0)
    status = re.search(r"(?m)^status=(\d{3})\s*$", client.output)
    if status is None:
        pytest.fail("the gateway request did not report an HTTP status")
    cookies: SimpleCookie[str] = SimpleCookie()
    for line in client.output.splitlines():
        if line.lower().startswith("set-cookie:"):
            cookies.load(line.split(":", 1)[1].strip())
    return int(status[1]), cookies[REFRESH_COOKIE].value if REFRESH_COOKIE in cookies else ""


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


@pytest.fixture
def security_audit(api_client: RESTClient, security_cookie: str) -> tuple[RESTClient, str]:
    """Provide the authenticated API context for checking security audit events."""
    return api_client, security_cookie


def test_direct_https_detection_revokes_a_matching_browser_session(
    security_audit: tuple[RESTClient, str],
    security_cli_client: CLIClient,
    source_ip_cleanup: str,
    testadmin_cli_client: CLIClient,
    tmp_path: Path,
) -> None:
    """Verify a live test browser cannot refresh after the automation revokes it.

    Preparation: A Gateway session from Nginx's private namespace simulates verified HTTPS ingress.
    Action: Publish matching account and source evidence through the logging CLI.
    Expected result: The previously valid refresh cookie returns HTTP 401.
    """
    testadmin_cli_client.execute(
        "sudo -n /usr/bin/docker inspect --format '{{.State.Pid}}' lite-nas-nginx"
    )
    testadmin_cli_client.assert_exit_code(0)
    nginx_pid = testadmin_cli_client.output.strip()
    if not re.fullmatch(r"[1-9][0-9]*", nginx_pid):
        pytest.fail("the running Nginx container did not report a PID")
    ingress = (nginx_pid, source_ip_cleanup)
    payload = tmp_path / "request.json"
    payload.touch(mode=0o600)
    payload.write_text(json.dumps(CREDENTIALS), encoding="utf-8")
    if SESSION_COOKIE_FILTER not in testadmin_cli_client.logger.filters:
        testadmin_cli_client.logger.addFilter(SESSION_COOKIE_FILTER)
    try:
        status, refresh = gateway_request(testadmin_cli_client, ingress, LOGIN_ENDPOINT, payload)
    finally:
        payload.write_text("{}", encoding="utf-8")
    if status != HTTPStatus.OK or not refresh:
        pytest.fail(f"test browser login did not issue a refresh cookie: HTTP {status}")
    try:
        status, rotated = gateway_request(
            testadmin_cli_client,
            ingress,
            REFRESH_ENDPOINT,
            payload,
            refresh,
        )
        if status != HTTPStatus.OK or not rotated:
            pytest.fail(f"test browser session could not refresh before revocation: HTTP {status}")
        refresh = rotated
        account = publish_https_alert(security_cli_client, source_ip_cleanup, CREDENTIALS["login"])
        if not wait_for_revocation(*security_audit, account, source_ip_cleanup):
            pytest.fail("the matching browser session was not reported revoked")
        status, _ = gateway_request(
            testadmin_cli_client,
            ingress,
            REFRESH_ENDPOINT,
            payload,
            refresh,
        )
        expect(status).to_be(HTTPStatus.UNAUTHORIZED)
    finally:
        gateway_request(
            testadmin_cli_client,
            ingress,
            "/api/auth/logout",
            payload,
            refresh,
        )
