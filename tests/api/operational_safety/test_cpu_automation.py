"""Installed CPU automation tests with independent kernel policy read-back."""

import os
import time
from collections.abc import Callable, Generator
from http import HTTPStatus
from pathlib import Path

import pytest
from api.file_service.conftest import ACCESS_COOKIE
from constants import (
    SECURITY_LOGGING_MANAGER_LOGIN,
    SECURITY_LOGGING_MANAGER_PASSWORD,
    SYSTEM_LOGGING_MANAGER_CLI_BINARY,
)
from fixtures.security_automation import execute_alert_command, new_alert_id, run_automation_cli
from hyperiontf import CLIClient, RESTClient, expect

pytestmark = [pytest.mark.api, pytest.mark.OperationalSafetyAutomation, pytest.mark.WebGateway]
BASE = "/api/system/automations"
SYSFS = Path("/sys/devices/system/cpu/cpufreq")
RULE_PREFIX = {"cpu_warning": "snstwrn", "cpu_error": "snsterr", "cpu_critical": "snstcrit"}
HOST_TIMEOUT = 90


def cpu_caps() -> tuple[int, ...]:
    """Read every live kernel policy ceiling in kHz."""
    return tuple(int(path.read_text()) for path in sorted(SYSFS.glob("policy*/scaling_max_freq")))


def await_condition(check: Callable[[], bool], timeout: float = HOST_TIMEOUT) -> bool:
    """Poll a real host or API observation up to the test enrollment deadline."""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if check():
            return True
        time.sleep(0.5)
    return False


def list_items(
    api_client: RESTClient, security_cookie: str, resource: str, key: str
) -> list[dict[str, object]]:
    """Read the installed gateway's published rule or task inventory."""
    response = api_client.get(path=f"{BASE}/{resource}", cookies={ACCESS_COOKIE: security_cookie})
    if response.status != HTTPStatus.OK:
        pytest.fail(f"{resource} returned HTTP {response.status}")
    return [item for item in (response.body["data"][key] or []) if isinstance(item, dict)]


@pytest.fixture
def cpu_rules(api_client: RESTClient, security_cookie: str) -> dict[str, dict[str, object]]:
    """Require the hardware-specific three-stage example on a dedicated test host."""
    if os.environ.get("LITENAS_OPERATIONAL_SAFETY_ENROLLMENT") != "1":
        pytest.skip("set LITENAS_OPERATIONAL_SAFETY_ENROLLMENT=1 on an enrolled CPU test host")
    rules = {
        str(rule["id"]): rule for rule in list_items(api_client, security_cookie, "rules", "rules")
    }
    missing = [rule_id for rule_id in RULE_PREFIX if not rules.get(rule_id, {}).get("enabled")]
    if missing:
        pytest.fail(f"enrolled CPU stage rules are missing or disabled: {missing}")
    observed = cpu_caps()
    normal = rules["cpu_warning"]["normal_khz"]
    if not observed or set(observed) != {normal}:
        pytest.fail(
            f"expected all live CPU policies at the enrolled normal cap {normal}: {observed}"
        )
    if list_items(api_client, security_cookie, "tasks", "items"):
        pytest.fail("the test host already has active CPU tasks")
    return rules


@pytest.fixture
def cpu_alert(
    operator_cli_client: CLIClient, cpu_rules: dict[str, dict[str, object]]
) -> Generator[tuple[Callable[[str], str], Callable[[str], None]], None, None]:
    """Create and normalize test-owned sensor alerts via System Logging Manager."""
    pending: set[str] = set()

    def publish(rule_id: str) -> str:
        event_id = new_alert_id(RULE_PREFIX[rule_id])
        execute_alert_command(
            operator_cli_client,
            SYSTEM_LOGGING_MANAGER_CLI_BINARY,
            "createEvent",
            {
                "event_id": event_id,
                "category": "sensor.temperature.cpu",
                "severity": rule_id.removeprefix("cpu_"),
                "source": "sensor-monitor",
                "message": "Synthetic system-test CPU temperature threshold",
                "email": False,
            },
        )
        pending.add(event_id)
        return event_id

    def normalize(event_id: str) -> None:
        execute_alert_command(
            operator_cli_client,
            SYSTEM_LOGGING_MANAGER_CLI_BINARY,
            "updateEventState",
            {"event_id": event_id, "status": "normal"},
        )
        pending.discard(event_id)

    try:
        yield publish, normalize
    finally:
        for event_id in sorted(pending):
            normalize(event_id)
        normal = cpu_rules["cpu_warning"]["normal_khz"]
        if not await_condition(lambda: set(cpu_caps()) == {normal}):
            pytest.fail(f"all CPU policies must recover to {normal} kHz, observed {cpu_caps()}")


def test_safety_rules_endpoint_is_available(api_client: RESTClient, security_cookie: str) -> None:
    """Verify the installed service serves its rule inventory, which may be empty.

    Preparation: An authenticated security operator has a running gateway.
    Action: Read the operational safety rule inventory.
    Expected result: The gateway returns HTTP 200.
    """
    response = api_client.get(path=f"{BASE}/rules", cookies={ACCESS_COOKIE: security_cookie})
    expect(response.status).to_be(HTTPStatus.OK)


@pytest.mark.parametrize("rule_id", RULE_PREFIX)
def test_sensor_alert_applies_configured_kernel_cap(
    cpu_rules: dict[str, dict[str, object]],
    cpu_alert: tuple[Callable[[str], str], Callable[[str], None]],
    rule_id: str,
) -> None:
    """Verify a sensor alert activates the configured CPU protection stage.

    Preparation: A dedicated CPU host starts at its enrolled normal ceiling.
    Action: Publish one synthetic warning, error, or critical temperature alert.
    Expected result: Every kernel CPU policy reaches the stage's configured cap.
    """
    publish, _ = cpu_alert
    publish(rule_id)
    active = cpu_rules[rule_id]["active_khz"]
    expect(await_condition(lambda: set(cpu_caps()) == {active})).to_be(True)


def test_normalized_sensor_alert_restores_the_kernel_cap(
    cpu_rules: dict[str, dict[str, object]],
    cpu_alert: tuple[Callable[[str], str], Callable[[str], None]],
) -> None:
    """Verify normalizing a source finishes the reverse CPU recovery chain.

    Preparation: A synthetic critical alert drives the live policies to its cap.
    Action: Normalize the alert through System Logging Manager CLI.
    Expected result: All live policies return to the enrolled normal cap.
    """
    publish, normalize = cpu_alert
    event_id = publish("cpu_critical")
    active = cpu_rules["cpu_critical"]["active_khz"]
    if not await_condition(lambda: set(cpu_caps()) == {active}):
        pytest.fail(f"critical CPU cap {active} was never applied")
    normalize(event_id)
    normal = cpu_rules["cpu_warning"]["normal_khz"]
    expect(await_condition(lambda: set(cpu_caps()) == {normal})).to_be(True)


def test_stage_recovery_publishes_its_normal_event(
    api_client: RESTClient,
    security_cookie: str,
    cpu_rules: dict[str, dict[str, object]],
    cpu_alert: tuple[Callable[[str], str], Callable[[str], None]],
) -> None:
    """Verify the final normalizer publishes the configured host recovery record.

    Preparation: An enrolled warning stage has a normal-record rule and a live cap.
    Action: Normalize a synthetic warning after the configured cap is applied.
    Expected result: System Logging Manager contains a new normal recovery event.
    """
    prefix = cpu_rules.get("cpu_normal", {}).get("output_id_prefix")
    if not isinstance(prefix, str) or not prefix:
        pytest.fail("the enrolled CPU chain must include its normal-record rule")

    def get_records() -> list[dict[str, object]]:
        response = api_client.get(
            path="/api/alerts/system?page=1&size=100",
            cookies={ACCESS_COOKIE: security_cookie},
        )
        if response.status != HTTPStatus.OK:
            pytest.fail(f"system alert list returned HTTP {response.status}")
        records = response.body.get("data", {}).get("items", [])
        return [record for record in records if isinstance(record, dict)]

    previous = max((int(str(record["RecID"])) for record in get_records()), default=0)
    publish, normalize = cpu_alert
    event_id = publish("cpu_warning")
    active = cpu_rules["cpu_warning"]["active_khz"]
    if not await_condition(lambda: set(cpu_caps()) == {active}):
        pytest.fail(f"warning CPU cap {active} was never applied")
    normalize(event_id)

    def has_normal_record() -> bool:
        return any(
            int(str(record["RecID"])) > previous
            and str(record.get("EventID", "")).startswith(f"{prefix}_")
            and record.get("Source") == "operational-safety-automation"
            and record.get("Status") == "normal"
            for record in get_records()
        )

    expect(await_condition(has_normal_record)).to_be(True)


def test_new_source_alert_resets_recovery_cooldown(
    api_client: RESTClient,
    security_cookie: str,
    cpu_alert: tuple[Callable[[str], str], Callable[[str], None]],
) -> None:
    """Verify a new warning cancels the existing stage's recovery countdown.

    Preparation: Normalize a warning and wait until its task reports a cooldown.
    Action: Publish another warning while the task is cooling.
    Expected result: The same task returns to warning with no cooldown deadline.
    """
    publish, normalize = cpu_alert
    event_id = publish("cpu_warning")

    def warning_task() -> dict[str, object]:
        for task in list_items(api_client, security_cookie, "tasks", "items"):
            if task["rule_id"] == "cpu_warning":
                return task
        return {}

    if not await_condition(lambda: warning_task().get("level") == "warning"):
        pytest.fail("the warning task did not activate")
    normalize(event_id)
    if not await_condition(lambda: bool(warning_task().get("cooldown_until"))):
        pytest.fail("the warning task did not enter cooldown")
    task_id = warning_task().get("id")
    next_event_id = publish("cpu_warning")

    def warning_resumed() -> bool:
        task = warning_task()
        alerts = task.get("active_alert_ids")
        return (
            task.get("id") == task_id
            and task.get("level") == "warning"
            and not task.get("cooldown_until")
            and isinstance(alerts, list)
            and next_event_id in alerts
        )

    expect(await_condition(warning_resumed)).to_be(True)


def test_cpu_cli_restores_the_previous_kernel_cap(
    security_cli_client: CLIClient, cpu_rules: dict[str, dict[str, object]]
) -> None:
    """Verify the authenticated CLI can restore a CPU cap after a manual mitigation.

    Preparation: An idle enrolled host has uniform normal and warning limits.
    Action: Apply the warning limit and restore the normal limit through the CLI.
    Expected result: Every kernel policy returns to the original limit.
    """
    identity = (SECURITY_LOGGING_MANAGER_LOGIN, SECURITY_LOGGING_MANAGER_PASSWORD)
    active = str(cpu_rules["cpu_warning"]["active_khz"])
    normal = str(cpu_rules["cpu_warning"]["normal_khz"])
    try:
        run_automation_cli(security_cli_client, *identity, "cpu-set-cap", active, "--yes")
        if set(cpu_caps()) != {int(active)}:
            pytest.fail(f"manual warning cap {active} was not applied to every policy")
    finally:
        run_automation_cli(security_cli_client, *identity, "cpu-set-cap", normal, "--yes")
    expect(set(cpu_caps())).to_be({int(normal)})
