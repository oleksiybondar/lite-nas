"""System infrastructure test suite for deployed AppArmor policy profiles."""

import json
import shlex
from typing import TypeGuard

import pytest
from hyperiontf import CLIClient, expect

APPARMOR_PROFILE_CASES = [
    pytest.param("lite-nas-auth-container", id="auth-service-profile"),
    pytest.param("/usr/libexec/lite-nas/rbac-service", id="rbac-service-profile"),
    pytest.param("/usr/libexec/lite-nas/resources-monitor", id="resources-monitor-profile"),
    pytest.param(
        "lite-nas-system-metrics",
        marks=pytest.mark.SystemMetrics,
        id="system-metrics-profile",
    ),
    pytest.param(
        "lite-nas-network-metrics",
        marks=pytest.mark.NetworkMetrics,
        id="network-metrics-profile",
    ),
    pytest.param(
        "lite-nas-log-analysis",
        marks=pytest.mark.LogAnalysis,
        id="log-analysis-profile",
    ),
    pytest.param(
        "lite-nas-network-security",
        marks=pytest.mark.NetworkSecurity,
        id="network-security-profile",
    ),
    pytest.param("lite-nas-zfs-metrics", marks=pytest.mark.ZFSMetrics, id="zfs-metrics-profile"),
    pytest.param(
        "lite-nas-system-logging-manager",
        marks=pytest.mark.SystemLoggingManager,
        id="system-logging-manager-profile",
    ),
    pytest.param(
        "lite-nas-security-logging-manager",
        marks=pytest.mark.SecurityLoggingManager,
        id="security-logging-manager-profile",
    ),
    pytest.param(
        "lite-nas-system-email-notifier",
        marks=pytest.mark.SystemEmailNotifier,
        id="system-email-notifier-profile",
    ),
    pytest.param(
        "lite-nas-security-email-notifier",
        marks=pytest.mark.SecurityEmailNotifier,
        id="security-email-notifier-profile",
    ),
    pytest.param(
        "lite-nas-antivirus-container",
        marks=pytest.mark.Antivirus,
        id="antivirus-container-profile",
    ),
    pytest.param(
        "lite-nas-docker-manager",
        marks=pytest.mark.DockerManager,
        id="docker-manager-profile",
    ),
    pytest.param(
        "lite-nas-moments-api",
        marks=pytest.mark.Moments,
        id="moments-api-profile",
    ),
    pytest.param(
        "lite-nas-moments-media-processor",
        marks=pytest.mark.Moments,
        id="moments-media-processor-profile",
    ),
    pytest.param(
        "lite-nas-users-manager",
        marks=pytest.mark.UsersManager,
        id="users-manager-profile",
    ),
    pytest.param("/usr/libexec/lite-nas/web-gateway", id="web-gateway-profile"),
    pytest.param(
        "lite-nas-stream-service",
        marks=pytest.mark.StreamService,
        id="stream-service-profile",
    ),
    pytest.param("/usr/libexec/lite-nas/system-metrics-cli", id="system-metrics-cli-profile"),
    pytest.param(
        "lite-nas-file-service",
        marks=pytest.mark.FileService,
        id="file-service-container-profile",
    ),
    pytest.param(
        "lite-nas-file-service//lite-nas-file-operations",
        marks=pytest.mark.FileService,
        id="file-service-operations-profile",
    ),
    pytest.param(
        "lite-nas-file-service//lite-nas-file-writer",
        marks=pytest.mark.FileService,
        id="file-service-writer-profile",
    ),
    pytest.param("/usr/libexec/lite-nas/zfs-metrics-cli", id="zfs-metrics-cli-profile"),
    pytest.param(
        "/usr/libexec/lite-nas/system-logging-manager-cli",
        id="system-logging-manager-cli-profile",
    ),
    pytest.param(
        "/usr/libexec/lite-nas/security-logging-manager-cli",
        id="security-logging-manager-cli-profile",
    ),
    pytest.param(
        "lite-nas-security-automation",
        marks=pytest.mark.SecurityAutomation,
        id="security-automation-profile",
    ),
    pytest.param(
        "lite-nas-security-automation-effect",
        marks=pytest.mark.SecurityAutomation,
        id="security-automation-effect-profile",
    ),
    pytest.param(
        "lite-nas-operational-safety-automation",
        marks=pytest.mark.OperationalSafetyAutomation,
        id="operational-safety-automation-profile",
    ),
    pytest.param(
        "lite-nas-operational-safety-automation-effect",
        marks=pytest.mark.OperationalSafetyAutomation,
        id="operational-safety-automation-effect-profile",
    ),
    pytest.param("lite-nas-nginx", marks=pytest.mark.Nginx, id="nginx-profile"),
    pytest.param("lite-nas-nats", marks=pytest.mark.NATS, id="nats-profile"),
    pytest.param("lite-nas-postfix", marks=pytest.mark.Postfix, id="postfix-profile"),
]

APPARMOR_WRAPPED_STATUS_SCHEMA: dict[str, object] = {
    "type": "object",
    "required": ["profiles"],
    "properties": {
        "version": {"type": ["string", "number"]},
        "profiles": {
            "type": "object",
            "additionalProperties": {"type": "string"},
        },
    },
    "additionalProperties": True,
}

APPARMOR_BARE_STATUS_SCHEMA: dict[str, object] = {
    "type": "object",
    "additionalProperties": {"type": "string"},
}

APPARMOR_STATUS_SCHEMA: dict[str, object] = {
    "anyOf": [APPARMOR_WRAPPED_STATUS_SCHEMA, APPARMOR_BARE_STATUS_SCHEMA],
}

EXPLICIT_CPU_QUOTA_CONTAINER_PROFILES = [
    pytest.param(
        "usr.libexec.lite-nas.auth-container",
        marks=pytest.mark.Auth,
        id="auth-service",
    ),
    pytest.param(
        "usr.libexec.lite-nas.docker-manager-container",
        marks=pytest.mark.DockerManager,
        id="docker-manager",
    ),
    pytest.param(
        "usr.libexec.lite-nas.moments-api-container",
        marks=pytest.mark.Moments,
        id="moments-api",
    ),
    pytest.param(
        "usr.libexec.lite-nas.moments-media-processor-container",
        marks=pytest.mark.Moments,
        id="moments-media-processor",
    ),
    pytest.param(
        "usr.libexec.lite-nas.users-manager-container",
        marks=pytest.mark.UsersManager,
        id="users-manager",
    ),
]


class ProfileNotFoundError(AssertionError):
    """Raised when a filtered aa-status payload does not contain the expected profile key."""

    def __init__(self, profile_name: str, available_profiles: list[str]) -> None:
        super().__init__(
            f"Expected profile {profile_name!r} in aa-status JSON, got keys: "
            f"{available_profiles!r}"
        )


class ProfileModeMismatchError(AssertionError):
    """Raised when a filtered aa-status profile does not report enforce mode."""

    def __init__(self, profile_name: str, actual_mode: str) -> None:
        super().__init__(f"Expected profile {profile_name!r} in enforce mode, got {actual_mode!r}")


class JSONPayloadNotFoundError(AssertionError):
    """Raised when aa-status output does not include parseable JSON payload."""

    def __init__(self, output: str) -> None:
        super().__init__(f"aa-status did not return parseable JSON output: {output!r}")


class InvalidProfileStatesMappingError(AssertionError):
    """Raised when aa-status JSON does not expose a string-to-string profile mapping."""

    def __init__(self, value: object) -> None:
        super().__init__(f"Expected string profile mapping, got {value!r}")


class ObsoleteProfileLoadedError(AssertionError):
    """Raised when an obsolete host profile remains loaded."""

    def __init__(self, profile_name: str) -> None:
        super().__init__(f"Obsolete host Auth Service profile remains loaded: {profile_name}")


def assert_profile_count(
    testsudo_cli_client: CLIClient,
    profile_name: str,
    *,
    enforce_mode_only: bool,
) -> None:
    """Verify filtered aa-status JSON output contains the expected profile state."""
    mode_filter = "--filter.mode=enforce " if enforce_mode_only else ""
    testsudo_cli_client.execute(
        "sudo -n aa-status "
        "--show=profiles "
        f"{mode_filter}"
        f"--filter.profiles={shlex.quote(profile_name)} "
        "--json --quiet"
    )
    testsudo_cli_client.assert_exit_code(0)
    payload = extract_json_payload(testsudo_cli_client.output)
    profile_states = extract_profile_states(payload)
    if profile_name not in profile_states:
        raise ProfileNotFoundError(profile_name, sorted(profile_states.keys()))
    if enforce_mode_only and profile_states[profile_name] != "enforce":
        raise ProfileModeMismatchError(profile_name, profile_states[profile_name])


def extract_json_payload(output: str) -> object:
    """Parse the widest JSON document from aa-status output with possible shell noise."""
    decoder = json.JSONDecoder()
    best_payload: object | None = None
    best_length = -1

    for index, char in enumerate(output):
        if char not in "[{":
            continue
        try:
            parsed, end = decoder.raw_decode(output[index:])
        except json.JSONDecodeError:
            continue
        if end > best_length:
            best_payload = parsed
            best_length = end

    if best_payload is None:
        raise JSONPayloadNotFoundError(output)
    return best_payload


def extract_profile_states(payload: object) -> dict[str, str]:
    """Validate aa-status payload shape and return profile->mode mapping."""
    expect(payload).to_match_schema(APPARMOR_STATUS_SCHEMA)

    if isinstance(payload, dict) and "profiles" in payload:
        expect(payload).to_match_schema(APPARMOR_WRAPPED_STATUS_SCHEMA)
        profiles = payload["profiles"]
        if is_profile_states_mapping(profiles):
            return dict(profiles)
        raise InvalidProfileStatesMappingError(profiles)

    expect(payload).to_match_schema(APPARMOR_BARE_STATUS_SCHEMA)
    if is_profile_states_mapping(payload):
        return dict(payload)
    raise InvalidProfileStatesMappingError(payload)


def is_profile_states_mapping(value: object) -> TypeGuard[dict[str, str]]:
    """Report whether a decoded JSON value is a profile-to-mode string mapping."""
    if not isinstance(value, dict):
        return False

    return all(isinstance(key, str) and isinstance(item, str) for key, item in value.items())


@pytest.mark.infra
@pytest.mark.AppArmor
def test_apparmor_reports_enabled(testsudo_cli_client: CLIClient) -> None:
    """Test case: AppArmor kernel feature is enabled on the system.

    Preparation:
    - The LiteNAS package has been deployed on a host with AppArmor runtime installed.
    - The restricted sudo test user can execute `aa-status` without a password.

    Action:
    - Run `aa-status --enabled` via sudo.

    Expected result:
    - The command exits successfully, indicating AppArmor is enabled.
    """
    testsudo_cli_client.execute("sudo -n aa-status --enabled")
    testsudo_cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
def test_apparmor_service_is_active(cli_client: CLIClient) -> None:
    """Test case: AppArmor userspace service is active.

    Preparation:
    - The LiteNAS package has been deployed on a host where AppArmor service is managed by systemd.

    Action:
    - Query systemd active state for `apparmor`.

    Expected result:
    - The AppArmor service reports `active`.
    """
    cli_client.execute("systemctl is-active apparmor")
    cli_client.assert_output_contains("active")


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.parametrize("profile_name", APPARMOR_PROFILE_CASES)
def test_apparmor_profile_is_loaded(
    testsudo_cli_client: CLIClient,
    profile_name: str,
) -> None:
    """Test case: expected AppArmor profile is loaded.

    Preparation:
    - The LiteNAS package has been deployed with AppArmor profile files installed.
    - The restricted sudo test user can execute `aa-status` without a password.

    Action:
    - Query `aa-status` for the profile count using an exact profile filter.

    Expected result:
    - Exactly one matching loaded profile is present.
    """
    assert_profile_count(testsudo_cli_client, profile_name, enforce_mode_only=False)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.parametrize("profile_name", APPARMOR_PROFILE_CASES)
def test_apparmor_profile_is_in_enforce_mode(
    testsudo_cli_client: CLIClient,
    profile_name: str,
) -> None:
    """Test case: expected AppArmor profile is loaded in enforce mode.

    Preparation:
    - The LiteNAS package has been deployed with AppArmor profile files installed.
    - The restricted sudo test user can execute `aa-status` without a password.

    Action:
    - Query `aa-status` for the profile count using both profile and enforce-mode filters.

    Expected result:
    - Exactly one matching profile is reported in enforce mode.
    """
    assert_profile_count(testsudo_cli_client, profile_name, enforce_mode_only=True)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.parametrize("profile_file", EXPLICIT_CPU_QUOTA_CONTAINER_PROFILES)
def test_go_container_apparmor_explicitly_allows_cpu_quota_read(
    cli_client: CLIClient, profile_file: str
) -> None:
    """Test case: Go containers have an explicit read-only CPU quota rule.

    Preparation:
    - The LiteNAS package has installed the selected container AppArmor profile.

    Action:
    - Check the installed profile for read-only access to `cpu.max`.

    Expected result:
    - The Go runtime can inspect its CPU quota without generating AppArmor denials.
    """
    profile_path = shlex.quote(f"/etc/apparmor.d/{profile_file}")
    cli_client.execute(f"grep -Fxq '  /sys/fs/cgroup/cpu.max r,' {profile_path}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.RBAC
def test_rbac_apparmor_allows_resolved_id_executable(cli_client: CLIClient) -> None:
    """Test case: RBAC AppArmor permits the resolved `id` executable.

    Preparation:
    - The LiteNAS package has installed the RBAC service AppArmor profile.

    Action:
    - Check the installed profile for the executable path reported by the kernel audit log.

    Expected result:
    - RBAC can resolve host account groups without an AppArmor execution denial.
    """
    cli_client.execute(
        "grep -Fxq '  /usr/lib/cargo/bin/coreutils/id ix,' "
        "/etc/apparmor.d/usr.libexec.lite-nas.rbac-service"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.FileService
def test_file_service_apparmor_allows_resolved_sudo_executable(
    cli_client: CLIClient,
) -> None:
    """Test case: File Service AppArmor permits the resolved sudo executable.

    Preparation:
    - The LiteNAS package has installed the File Service AppArmor profile.

    Action:
    - Check the installed profile for the sudo executable path reported by the kernel audit log.

    Expected result:
    - File Service can launch its narrowly scoped user-identity operations
      without an AppArmor denial.
    """
    cli_client.execute(
        "grep -Fxq '  /usr/bin/sudo.ws ix,' " "/etc/apparmor.d/lite-nas-file-service"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.StreamService
def test_stream_service_apparmor_allows_resolved_sudo_executable(
    cli_client: CLIClient,
) -> None:
    """Test case: Stream Service AppArmor permits the resolved sudo executable.

    Preparation:
    - The LiteNAS package has installed the Stream Service AppArmor profile.

    Action:
    - Check the installed profile for the sudo executable's resolved path.

    Expected result:
    - Stream Service can start its fixed user-scoped media helper without an AppArmor denial.
    """
    cli_client.execute(
        "grep -Fxq '  /usr/bin/sudo.ws ix,' " "/etc/apparmor.d/lite-nas-stream-service"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.UsersManager
@pytest.mark.parametrize(
    "rule",
    [
        pytest.param("  link /etc/passwd.lock -> /etc/passwd.[0-9]*,", id="passwd-lock-link"),
        pytest.param("  /etc/passwd.lock w,", id="passwd-lock-cleanup"),
        pytest.param("  link /etc/group.lock -> /etc/group.[0-9]*,", id="group-lock-link"),
        pytest.param("  /etc/group.lock w,", id="group-lock-cleanup"),
        pytest.param("  link /etc/shadow.lock -> /etc/shadow.[0-9]*,", id="shadow-lock-link"),
        pytest.param("  /etc/shadow.lock w,", id="shadow-lock-cleanup"),
        pytest.param("  link /etc/gshadow.lock -> /etc/gshadow.[0-9]*,", id="gshadow-lock-link"),
        pytest.param("  /etc/gshadow.lock w,", id="gshadow-lock-cleanup"),
        pytest.param("  link /etc/subuid.lock -> /etc/subuid.[0-9]*,", id="subuid-lock-link"),
        pytest.param("  /etc/subuid.lock w,", id="subuid-lock-cleanup"),
        pytest.param("  link /etc/subgid.lock -> /etc/subgid.[0-9]*,", id="subgid-lock-link"),
        pytest.param("  /etc/subgid.lock w,", id="subgid-lock-cleanup"),
    ],
)
def test_users_manager_apparmor_allows_account_tool_lock_operations(
    cli_client: CLIClient,
    rule: str,
) -> None:
    """Test case: Users Manager permits only the account-tool lock operations.

    Preparation:
    - The LiteNAS package has installed the Users Manager AppArmor profile.

    Action:
    - Check the installed profile for one exact account or subordinate-ID lock rule.

    Expected result:
    - Account tools can handle fixed lock files without wildcard file-write access under `/etc`.
    """
    profile_path = "/etc/apparmor.d/usr.libexec.lite-nas.users-manager-container"
    cli_client.execute(f"grep -Fxq {shlex.quote(rule)} {shlex.quote(profile_path)}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.Antivirus
@pytest.mark.parametrize(
    "rule",
    [
        pytest.param("  include <abstractions/authentication>", id="pam-authentication-helper"),
        pytest.param("  /etc/sudoers.d/ r,", id="sudoers-directory"),
        pytest.param("  /etc/sudoers.d/** r,", id="sudoers-files"),
        pytest.param("  /etc/pam.d/sudo r,", id="sudo-pam-config"),
        pytest.param("  /etc/pam.d/other r,", id="other-pam-config"),
        pytest.param("  /etc/pam.d/common-* r,", id="common-pam-configs"),
        pytest.param("  /etc/login.defs r,", id="login-definitions"),
        pytest.param("  /usr/bin/busctl ix,", id="busctl-executable"),
        pytest.param("  /run/dbus/system_bus_socket rw,", id="system-bus-socket"),
        pytest.param(
            '  dbus (send, receive) bus=system peer=(name="org.freedesktop.systemd1"),',
            id="systemd-dbus-peer",
        ),
    ],
)
def test_antivirus_apparmor_allows_sudo_pam_and_systemd_access(
    cli_client: CLIClient,
    rule: str,
) -> None:
    """Test case: Antivirus AppArmor permits sudo PAM and host systemd access.

    Preparation:
    - The LiteNAS package has installed the Antivirus container profile.

    Action:
    - Check the installed profile for one required sudoers, PAM, or systemd rule.

    Expected result:
    - The profile includes the required sudoers, PAM, or systemd rule.
    """
    cli_client.execute(
        f"grep -Fxq {shlex.quote(rule)} " "/etc/apparmor.d/usr.libexec.lite-nas.antivirus-container"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.Antivirus
def test_antivirus_apparmor_allows_resolved_sudo_executable(cli_client: CLIClient) -> None:
    """Test case: Antivirus AppArmor permits the resolved sudo executable.

    Preparation:
    - The LiteNAS package has installed the Antivirus container profile.

    Action:
    - Check the installed profile for the exact `sudo.ws` execute rule.

    Expected result:
    - AppArmor can authorize the executable path reported by the kernel audit log.
    """
    cli_client.execute(
        "grep -Fxq '  /usr/bin/sudo.ws ix,' "
        "/etc/apparmor.d/usr.libexec.lite-nas.antivirus-container"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.Antivirus
def test_antivirus_updater_apparmor_allows_null_log_lock(cli_client: CLIClient) -> None:
    """Test case: Antivirus updater AppArmor permits FreshClam to lock its null log.

    Preparation:
    - The LiteNAS package has installed the Antivirus updater profile.

    Action:
    - Check the installed profile for read, write, and file-lock permission on `/dev/null`.

    Expected result:
    - FreshClam can initialize its logger without a host log-file mount.
    """
    cli_client.execute(
        "grep -Fxq '  /dev/null rwk,' " "/etc/apparmor.d/usr.libexec.lite-nas.antivirus-updater"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
def test_legacy_auth_host_profile_is_not_loaded(testsudo_cli_client: CLIClient) -> None:
    """Test case: the obsolete host Auth Service profile is not loaded.

    Preparation:
    - The containerized Auth Service deployment has replaced its host profile.
    - The restricted sudo test user can execute `aa-status` without a password.

    Action:
    - Query `aa-status` for the former host executable profile.

    Expected result:
    - The former host profile is absent from the loaded profile mapping.
    """
    legacy_profile = "/usr/libexec/lite-nas/auth-service"
    testsudo_cli_client.execute(
        "sudo -n aa-status "
        "--show=profiles "
        f"--filter.profiles={shlex.quote(legacy_profile)} "
        "--json --quiet"
    )
    testsudo_cli_client.assert_exit_code(0)
    profile_states = extract_profile_states(extract_json_payload(testsudo_cli_client.output))
    if legacy_profile in profile_states:
        raise ObsoleteProfileLoadedError(legacy_profile)
