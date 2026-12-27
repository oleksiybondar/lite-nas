"""System infrastructure tests for Dockerized-service log ingestion and auditing."""

import shlex

import pytest
from hyperiontf import CLIClient

CONTAINER_LOGS = (
    ("lite-nas-auth", ("/var/log/lite-nas/auth-service.log",), pytest.mark.Auth, "auth"),
    (
        "lite-nas-docker-manager",
        ("/var/log/lite-nas/docker-manager.log",),
        pytest.mark.DockerManager,
        "docker-manager",
    ),
    (
        "lite-nas-nginx",
        ("/var/log/lite-nas/nginx-access.log", "/var/log/lite-nas/nginx-error.log"),
        pytest.mark.Nginx,
        "nginx",
    ),
    (
        "lite-nas-nats",
        ("/var/log/lite-nas/nats-server.log",),
        pytest.mark.NATS,
        "nats",
    ),
    (
        "lite-nas-postfix",
        ("/var/log/lite-nas/postfix.log",),
        pytest.mark.Postfix,
        "postfix",
    ),
    ("lite-nas-moments", ("/var/log/lite-nas/moments.log",), pytest.mark.Moments, "moments"),
    (
        "lite-nas-moments-media-processor",
        ("/var/log/lite-nas/moments-media-processor.log",),
        pytest.mark.Moments,
        "moments-media-processor",
    ),
    (
        "lite-nas-moments-captions",
        ("/var/log/lite-nas/moments-captions.log",),
        pytest.mark.Moments,
        "moments-captions",
    ),
    (
        "lite-nas-moments-vectors",
        ("/var/log/lite-nas/moments-vectors.log",),
        pytest.mark.Moments,
        "moments-vectors",
    ),
    (
        "lite-nas-moments-translate",
        ("/var/log/lite-nas/moments-translate.log",),
        pytest.mark.Moments,
        "moments-translate",
    ),
    (
        "lite-nas-zfs-manager",
        ("/var/log/lite-nas/zfs-manager.log",),
        pytest.mark.ZFSManager,
        "zfs-manager",
    ),
    (
        "lite-nas-zfs-metrics",
        ("/var/log/lite-nas/zfs-metrics.log",),
        pytest.mark.ZFSMetrics,
        "zfs-metrics",
    ),
    (
        "lite-nas-users-manager",
        ("/var/log/lite-nas/users-manager.log",),
        pytest.mark.UsersManager,
        "users-manager",
    ),
    (
        "lite-nas-system-email-notifier",
        ("/var/log/lite-nas/system-email-notifier.log",),
        pytest.mark.SystemEmailNotifier,
        "system-email-notifier",
    ),
    (
        "lite-nas-security-email-notifier",
        ("/var/log/lite-nas/security-email-notifier.log",),
        pytest.mark.SecurityEmailNotifier,
        "security-email-notifier",
    ),
    (
        "lite-nas-system-logging-manager",
        ("/var/log/lite-nas/system-logging-manager.log",),
        pytest.mark.SystemLoggingManager,
        "system-logging-manager",
    ),
    (
        "lite-nas-security-logging-manager",
        ("/var/log/lite-nas/security-logging-manager.log",),
        pytest.mark.SecurityLoggingManager,
        "security-logging-manager",
    ),
    (
        "lite-nas-system-metrics",
        ("/var/log/lite-nas/system-metrics.log",),
        pytest.mark.SystemMetrics,
        "system-metrics",
    ),
    (
        "lite-nas-network-metrics",
        ("/var/log/lite-nas/network-metrics.log",),
        pytest.mark.NetworkMetrics,
        "network-metrics",
    ),
    (
        "lite-nas-log-analysis",
        ("/var/log/lite-nas/log-analysis.log",),
        pytest.mark.LogAnalysis,
        "log-analysis",
    ),
)

CONTAINER_LOG_INPUT_CASES = [
    pytest.param(program, log_path, marks=domain_mark, id=f"{case_id}-{index}")
    for program, log_paths, domain_mark, case_id in CONTAINER_LOGS
    for index, log_path in enumerate(log_paths, start=1)
]

CONTAINER_PROGRAM_CASES = [
    pytest.param(program, marks=domain_mark, id=case_id)
    for program, _, domain_mark, case_id in CONTAINER_LOGS
]


@pytest.mark.infra
@pytest.mark.LogAnalysis
@pytest.mark.parametrize(("program", "log_path"), CONTAINER_LOG_INPUT_CASES)
def test_container_log_is_ingested_by_rsyslog(
    cli_client: CLIClient,
    program: str,
    log_path: str,
) -> None:
    """Test case: every Dockerized-service log has an rsyslog file input.

    Preparation:
    - LiteNAS rsyslog Log Analysis configuration is installed.

    Action:
    - Check for an `imfile` input matching the parametrized log path and program tag.

    Expected result:
    - The configured input reads that log file and assigns the container's fixed tag.
    """
    cli_client.execute(
        f'grep -F \'File="{log_path}" Tag="{program}"\' '
        "/etc/rsyslog.d/30-lite-nas-log-analysis.conf"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
@pytest.mark.parametrize(("_program", "log_path"), CONTAINER_LOG_INPUT_CASES)
def test_container_log_is_allowed_by_rsyslog_apparmor(
    cli_client: CLIClient,
    _program: str,
    log_path: str,
) -> None:
    """Test case: rsyslog AppArmor permits each configured LiteNAS log file.

    Preparation:
    - LiteNAS rsyslog AppArmor include is installed.

    Action:
    - Search its allowlist for the parametrized host log path.

    Expected result:
    - The exact application log file has read permission.
    """
    cli_client.execute(
        f"grep -Fxq '{log_path} r,' " "/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
@pytest.mark.parametrize("program", CONTAINER_PROGRAM_CASES)
def test_container_log_tag_is_forwarded_to_log_analysis(
    cli_client: CLIClient,
    program: str,
) -> None:
    """Test case: rsyslog forwards each Dockerized-service tag to Log Analysis.

    Preparation:
    - LiteNAS rsyslog Log Analysis configuration is installed.

    Action:
    - Search the forwarding condition for the parametrized container tag.

    Expected result:
    - The exact tag is selected for forwarding to the Log Analysis socket.
    """
    cli_client.execute(
        f"grep -F '$programname == \"{program}\"' " "/etc/rsyslog.d/30-lite-nas-log-analysis.conf"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
@pytest.mark.parametrize("program", CONTAINER_PROGRAM_CASES)
def test_container_has_an_enabled_log_analysis_security_rule(
    cli_client: CLIClient,
    program: str,
) -> None:
    """Test case: each Dockerized service has an active security-audit rule.

    Preparation:
    - LiteNAS Log Analysis JSON rule drop-ins are installed.

    Action:
    - Parse the drop-ins and find an enabled rule linked to a source for the container tag.

    Expected result:
    - At least one enabled rule with a non-empty event pattern references that source.
    """
    script = """import glob, json, sys
program = sys.argv[1]
matched = False
for path in glob.glob('/etc/lite-nas/log-analysis/rules.d/*.json'):
    with open(path, encoding='utf-8') as rules_file:
        document = json.load(rules_file)
    source_ids = {
        source['id']
        for source in document.get('sources', [])
        if program in source.get('programs', [])
    }
    matched = matched or any(
        rule.get('enabled') is True
        and rule.get('source') in source_ids
        and rule.get('category') == 'container_security_rejection'
        and bool(rule.get('pattern'))
        for rule in document.get('rules', [])
    )
raise SystemExit(0 if matched else 1)
"""
    cli_client.execute(f"python3 -c {shlex.quote(script)} {shlex.quote(program)}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
def test_log_analysis_rule_drop_ins_are_in_backup_scope(cli_client: CLIClient) -> None:
    """Test case: backup/restore covers the Log Analysis rule drop-in directory.

    Preparation:
    - LiteNAS backup/restore specifications are installed.

    Action:
    - Read the Log Analysis backup target for its rule and source assets.

    Expected result:
    - The backup specification includes `/etc/lite-nas/log-analysis`.
    """
    cli_client.execute(
        "grep -F 'path=/etc/lite-nas/log-analysis' " "/etc/lite-nas/backup.d/log-analysis.conf"
    )
    cli_client.assert_exit_code(0)
