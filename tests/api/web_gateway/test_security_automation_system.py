"""Installed gateway tests for Security Automation authorization and events."""

import time
from http import HTTPStatus

import pytest
from api.file_service.conftest import ACCESS_COOKIE, login_cookie
from constants import (
    SECURITY_LOGGING_MANAGER_LOGIN,
    SECURITY_LOGGING_MANAGER_PASSWORD,
    SYSTEM_LOGGING_MANAGER_OPERATOR_LOGIN,
    SYSTEM_LOGGING_MANAGER_OPERATOR_PASSWORD,
    TEST_SUDO_LOGIN,
    TEST_SUDO_PASSWORD,
)
from fixtures.api_client import RedactTestPassword
from fixtures.security_automation import publish_https_alert, run_automation_cli
from hyperiontf import CLIClient, RESTClient, expect

pytestmark = [pytest.mark.api, pytest.mark.SecurityAutomation, pytest.mark.WebGateway]
BASE = "/api/security/automations"


def has_new_automation_alert(items: list[object], latest: int, source_ip: str) -> bool:
    """Find a newer Security Automation alert for the test source address."""
    for item in items:
        if not isinstance(item, dict):
            continue
        if int(str(item.get("RecID", 0))) <= latest:
            continue
        if item.get("Source") != "security-automation":
            continue
        if source_ip in str(item.get("Message", "")):
            return True
    return False


@pytest.fixture(
    params=[
        pytest.param(
            (SYSTEM_LOGGING_MANAGER_OPERATOR_LOGIN, SYSTEM_LOGGING_MANAGER_OPERATOR_PASSWORD),
            id="operator",
        ),
        pytest.param((TEST_SUDO_LOGIN, TEST_SUDO_PASSWORD), id="restricted"),
    ]
)
def restricted_cookie(api_client: RESTClient, request: pytest.FixtureRequest) -> str:
    """Authenticate either non-security test role within this API suite."""
    login, password = request.param
    redactor = RedactTestPassword(password)
    api_client.logger.addFilter(redactor)
    try:
        return login_cookie(api_client, login, password)
    finally:
        api_client.logger.removeFilter(redactor)


@pytest.mark.parametrize("path", [f"{BASE}/rules", f"{BASE}/active"])
def test_operator_cannot_read_automation_api(
    api_client: RESTClient,
    restricted_cookie: str,
    path: str,
) -> None:
    """Test case: a non-security user cannot read automation state.

    Preparation:
    - The gateway is running and the general operator or restricted test user
      has a valid login without a security role.

    Action:
    - Request one Security Automation read endpoint as that user.

    Expected result:
    - The gateway denies access with HTTP 403.

    Requirement: security-automation/FR-009.
    """
    response = api_client.get(path=path, cookies={ACCESS_COOKIE: restricted_cookie})
    expect(response.status).to_be(403)


@pytest.mark.parametrize(
    ("path", "payload"),
    [
        (
            f"{BASE}/rules/network_reconnaissance/mitigate",
            {"operands": {"requester_ip_address": "198.18.254.250"}},
        ),
        (f"{BASE}/rules/network_reconnaissance/enabled", {"enabled": True}),
        (f"{BASE}/active/12345678/rollback", {"reason": "authorization test"}),
    ],
)
def test_operator_cannot_mutate_automation_api(
    api_client: RESTClient,
    restricted_cookie: str,
    path: str,
    payload: dict[str, object],
) -> None:
    """Test case: a non-security user cannot invoke automation controls.

    Preparation:
    - The gateway has issued a valid general-operator or restricted-user session.

    Action:
    - Submit one well-formed automation mutation request.

    Expected result:
    - The gateway denies the request with HTTP 403 before sending the RPC.

    Requirement: security-automation/FR-009.
    """
    if path.endswith("/enabled"):
        response = api_client.put(
            path=path, payload=payload, cookies={ACCESS_COOKIE: restricted_cookie}
        )
    else:
        response = api_client.post(
            path=path, payload=payload, cookies={ACCESS_COOKIE: restricted_cookie}
        )
    expect(response.status).to_be(403)


def test_security_operator_can_list_configured_rules(
    api_client: RESTClient, security_cookie: str
) -> None:
    """Test case: the security role can inspect packaged automation rules.

    Preparation:
    - The Security Automation service and gateway are running.

    Action:
    - Read the rule inventory as the security test account.

    Expected result:
    - The response contains the named network reconnaissance rule.

    Requirement: security-automation/FR-009, security-automation/FR-011.
    """
    response = api_client.get(path=f"{BASE}/rules", cookies={ACCESS_COOKIE: security_cookie})
    if response.status != HTTPStatus.OK:
        pytest.fail(f"automation rule list returned HTTP {response.status}")
    rules = response.body.get("data", {}).get("rules", [])
    expect(
        any(isinstance(rule, dict) and rule.get("id") == "network_reconnaissance" for rule in rules)
    ).to_be(True)


def test_force_mitigation_is_visible_in_security_alert_api(
    api_client: RESTClient,
    security_cookie: str,
    security_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Test case: an applied automation effect emits a retrievable alert.

    Preparation:
    - The dedicated host has enrolled the network reconnaissance action.
    - The test source has no preexisting automation incident.

    Action:
    - Force mitigation through the authenticated CLI and read security events.

    Expected result:
    - A new security alert identifies this rule and source IP.

    Requirement: security-automation/FR-007, security-automation/FR-009.
    """
    path = "/api/alerts/security?page=1&size=500"
    before = api_client.get(path=path, cookies={ACCESS_COOKIE: security_cookie})
    if before.status != HTTPStatus.OK:
        pytest.fail(f"security alert list returned HTTP {before.status}")
    prior = before.body.get("data", {}).get("items", [])
    latest = max(
        (int(str(item.get("RecID", 0))) for item in prior if isinstance(item, dict)),
        default=0,
    )
    run_automation_cli(
        security_cli_client,
        SECURITY_LOGGING_MANAGER_LOGIN,
        SECURITY_LOGGING_MANAGER_PASSWORD,
        "force-mitigate",
        "network_reconnaissance",
        f"requester_ip_address={source_ip_cleanup}",
        "--yes",
    )
    found = False
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        response = api_client.get(path=path, cookies={ACCESS_COOKIE: security_cookie})
        if response.status != HTTPStatus.OK:
            pytest.fail(f"security alert list returned HTTP {response.status}")
        items = response.body.get("data", {}).get("items", [])
        found = has_new_automation_alert(items, latest, source_ip_cleanup)
        if found:
            break
        time.sleep(0.5)
    expect(found).to_be(True)


def test_direct_https_alert_reaches_the_web_session_revoke_handler(
    api_client: RESTClient,
    security_cookie: str,
    security_cli_client: CLIClient,
    source_ip_cleanup: str,
) -> None:
    """Verify Auth evaluates a web-session revocation scoped to the alert identity.

    Preparation: A dedicated installation has the packaged web rule enabled.
    Action: Publish a synthetic direct HTTPS observation for an unused account.
    Expected result: The security audit records zero matching web sessions.
    """
    account = publish_https_alert(security_cli_client, source_ip_cleanup)
    deadline = time.monotonic() + 30
    found = False
    while time.monotonic() < deadline:
        response = api_client.get(
            path="/api/alerts/security?page=1&size=100",
            cookies={ACCESS_COOKIE: security_cookie},
        )
        if response.status != HTTPStatus.OK:
            pytest.fail(f"security alert list returned HTTP {response.status}")
        found = any(
            isinstance(alert, dict)
            and alert.get("Source") == "security-automation"
            and account in str(alert.get("Message"))
            and "Auth revoked 0 matching web sessions" in str(alert.get("Message"))
            for alert in response.body.get("data", {}).get("items", [])
        )
        if found:
            break
        time.sleep(0.5)
    expect(found).to_be(True)
