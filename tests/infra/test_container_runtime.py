"""System infrastructure tests for container logging and runtime policy."""

import shlex

import pytest
from hyperiontf import CLIClient


def _service_image(service: str) -> str:
    """Return a shell expression for the image ID used by the named service container."""
    container = shlex.quote(f"lite-nas-{service}")
    return f'''"$(docker container inspect --format='{{{{.Image}}}}' {container})"'''


@pytest.mark.infra
@pytest.mark.Docker
def test_lite_nas_base_bounds_apt_fetch_retries(cli_client: CLIClient) -> None:
    """Test case: LiteNAS image builds bound stalled APT network operations.

    Preparation:
    - The shared LiteNAS base image has been built from the current Dockerfile.

    Action:
    - Read the effective HTTP/HTTPS timeout and retry settings in the image.

    Expected result:
    - APT uses 30-second transport timeouts and retries failed fetches seven times.
    """
    cli_client.execute("docker run --rm --read-only lite-nas/lite-nas-base:1.0.0 apt-config dump")
    cli_client.assert_output_contains('Acquire::http::Timeout "30";')
    cli_client.assert_output_contains('Acquire::https::Timeout "30";')
    cli_client.assert_output_contains('Acquire::Retries "7";')


@pytest.mark.infra
@pytest.mark.Docker
def test_lite_nas_base_rejects_partial_apt_updates(cli_client: CLIClient) -> None:
    """Test case: APT must reject incomplete repository indexes during builds.

    Preparation:
    - Build the shared LiteNAS base image.

    Action:
    - Inspect the effective APT update error policy in the image.

    Expected result:
    - Any index fetch failure after retries makes the update fail.
    """
    cli_client.execute("docker run --rm --read-only lite-nas/lite-nas-base:1.0.0 apt-config dump")
    cli_client.assert_output_contains('APT::Update::Error-Mode "any";')


@pytest.mark.infra
@pytest.mark.parametrize(
    "service",
    [
        pytest.param(None, marks=pytest.mark.Docker, id="base"),
        pytest.param("postfix", marks=pytest.mark.Postfix),
    ],
)
def test_apt_build_steps_have_an_overall_deadline(
    cli_client: CLIClient, service: str | None
) -> None:
    """Test case: slow APT operations cannot keep image builds alive indefinitely.

    Preparation:
    - The shared base image exists or the Postfix container has been started.

    Action:
    - Inspect their recorded package-layer build commands.

    Expected result:
    - Both update and install commands have a 900-second wall-clock deadline.
    """
    image = _service_image(service) if service else "lite-nas/lite-nas-base:1.0.0"
    cli_client.execute(f"docker history --no-trunc --format='{{{{.CreatedBy}}}}' {image}")
    cli_client.assert_output_contains("timeout -k 10s 900s apt-get update")
    cli_client.assert_output_contains("timeout -k 10s 900s apt-get install")


@pytest.mark.infra
@pytest.mark.FileService
def test_file_service_image_contains_service_and_writer(cli_client: CLIClient) -> None:
    """Test case: File Service and its privileged helper are installed in the image.

    Preparation:
    - The File Service container is running from the packaged image.

    Action:
    - Check both executable paths inside the container.

    Expected result:
    - The service and writer helper are executable in the image.
    """
    cli_client.execute(
        "docker exec lite-nas-file-service "
        "test -x /usr/libexec/lite-nas/file-service "
        "&& docker exec lite-nas-file-service "
        "test -x /usr/libexec/lite-nas/lite-nas-file-writer"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.FileService
def test_file_service_image_has_local_service_shadow_entry(
    cli_client: CLIClient,
) -> None:
    """Test case: File Service image has a local locked account record for sudo PAM checks.

    Preparation:
    - The File Service container has been started from the current image.

    Action:
    - Search the image's shadow database for the service account without printing its entry.

    Expected result:
    - Sudo can validate the mapped service account without mounting host password hashes.
    """
    cli_client.execute(
        "docker run --rm --read-only --user 0:0 --entrypoint /bin/grep "
        f"{_service_image('file-service')} -Fxq "
        "'lite-nas-file-service:!:0:0:99999:7:::' /etc/shadow"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.StreamService
def test_stream_service_image_has_local_service_shadow_entry(
    cli_client: CLIClient,
) -> None:
    """Test case: Stream Service image has a local locked account record for sudo PAM checks.

    Preparation:
    - The Stream Service container has been started from the current image.

    Action:
    - Search the image's shadow database for the service account without printing its entry.

    Expected result:
    - Sudo can validate the mapped service account without mounting host password hashes.
    """
    cli_client.execute(
        "docker run --rm --read-only --user 0:0 --entrypoint /bin/grep "
        f"{_service_image('stream-service')} -Fxq "
        "'lite-nas-stream-service:!:0:0:99999:7:::' /etc/shadow"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.FileService
@pytest.mark.StreamService
def test_file_and_stream_binaries_are_not_installed_on_host(cli_client: CLIClient) -> None:
    """Test case: File and Stream Service application code is not retained on the host.

    Preparation:
    - The LiteNAS package upgrade has completed.

    Action:
    - Check the former host service and writer executable paths.

    Expected result:
    - The host has no File Service, Stream Service, or writer executable.
    """
    cli_client.execute(
        "test ! -e /usr/libexec/lite-nas/file-service "
        "&& test ! -e /usr/libexec/lite-nas/stream-service "
        "&& test ! -e /usr/libexec/lite-nas/lite-nas-file-writer "
        "&& test ! -e /usr/bin/lite-nas-file-writer"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.FileService
def test_file_service_host_mount_is_writable(cli_client: CLIClient) -> None:
    """Test case: File Service receives a writable host mount for its scoped helpers.

    Preparation:
    - File Service is running under its container AppArmor profile.

    Action:
    - Inspect the host-root mount's Docker read/write flag.

    Expected result:
    - The mount is writable for the confined user-scoped operations.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}"
        '{{if eq .Destination "/mnt/host"}}'
        "{{.RW}}{{end}}{{end}}' "
        "lite-nas-file-service"
    )
    cli_client.assert_output_contains("true")


@pytest.mark.infra
@pytest.mark.StreamService
def test_stream_service_host_mount_is_read_only(cli_client: CLIClient) -> None:
    """Test case: Stream Service cannot write through its host mount.

    Preparation:
    - Stream Service is running from the packaged image.

    Action:
    - Inspect the host-root mount's Docker read/write flag.

    Expected result:
    - The recursive host mount is read-only.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}"
        '{{if eq .Destination "/mnt/host"}}'
        "{{.RW}}{{end}}{{end}}' "
        "lite-nas-stream-service"
    )
    cli_client.assert_output_contains("false")


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_container_drops_to_its_runtime_user_with_bind_capability(
    cli_client: CLIClient,
) -> None:
    """Test case: Nginx receives only its bind capability after dropping root.

    Preparation:
    - The Nginx container service is running with its systemd unit installed.

    Action:
    - Inspect the container entrypoint, arguments, and added Linux capabilities.

    Expected result:
    - `setpriv` is the container entrypoint, and the container grants only
      `NET_BIND_SERVICE`, `SETUID`, and `SETGID` for the privilege drop.
    """
    cli_client.execute(
        "docker inspect --format='{{.Path}} {{json .Args}} {{json .HostConfig.CapAdd}}' "
        "lite-nas-nginx"
    )
    cli_client.assert_output_contains("/usr/bin/setpriv")
    cli_client.assert_output_contains("--ambient-caps=+net_bind_service")
    cli_client.assert_output_contains("NET_BIND_SERVICE")
    cli_client.assert_output_contains("SETUID")
    cli_client.assert_output_contains("SETGID")


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_container_uses_the_host_service_uid_and_gid(cli_client: CLIClient) -> None:
    """Test case: Nginx receives the host account's current numeric identity.

    Preparation:
    - The Nginx container service is running with its generated environment file.

    Action:
    - Compare the host account IDs with Nginx's privilege-drop arguments.

    Expected result:
    - Both IDs match the host account and are passed to `setpriv` for Nginx.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-nginx)" && gid="$(id -g lite-nas-nginx)" && '
        "args=\"$(docker inspect --format='{{json .Args}}' lite-nas-nginx)\" && "
        'case "$args" in *"--reuid=$uid"*"--regid=$gid"*) ;; *) exit 1 ;; esac'
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Antivirus
def test_antivirus_runs_as_host_user_with_read_search_capability(
    cli_client: CLIClient,
) -> None:
    """Test case: Antivirus has read/search access without running as root.

    Preparation:
    - The Antivirus service is running with its generated identity environment.

    Action:
    - Compare its process UID/GID and effective capabilities with the host account and groups.

    Expected result:
    - It runs as the host account with only `CAP_DAC_READ_SEARCH` effective.
    """
    script = """import grp, pwd, subprocess
account = pwd.getpwnam('lite-nas-antivirus')
pid = subprocess.check_output(
    ['docker', 'inspect', '--format={{.State.Pid}}', 'lite-nas-antivirus'],
    text=True,
).strip()
status = {}
with open(f'/proc/{pid}/status', encoding='utf-8') as status_file:
    for line in status_file:
        if ':' in line:
            key, value = line.split(':', 1)
            status[key] = value.strip()
actual = (
    status['Uid'].split()[1],
    status['Gid'].split()[1],
    int(status['CapEff'], 16),
    set(status['Groups'].split()),
    status['NoNewPrivs'],
)
expected = (
    str(account.pw_uid),
    str(account.pw_gid),
    1 << 2,
    {
        str(grp.getgrnam('lite-nas').gr_gid),
        str(grp.getgrnam('lite-nas-operator').gr_gid),
        str(grp.getgrnam('lite-nas-security').gr_gid),
    },
    '0',
)
assert actual == expected, f'Antivirus process identity/capabilities = {actual!r}'
"""
    cli_client.execute(f"python3 -c {shlex.quote(script)}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Antivirus
def test_antivirus_service_user_can_query_updater_through_sudo(
    cli_client: CLIClient,
) -> None:
    """Test case: the Antivirus account can query the host updater through sudo.

    Preparation:
    - The Antivirus container and updater systemd unit are installed on the host.

    Action:
    - Run the permitted system-scope updater state query as the mapped service identity.

    Expected result:
    - The host systemd query succeeds without a password prompt.
    """
    script = """import pwd, subprocess
account = pwd.getpwnam('lite-nas-antivirus')
uid = str(account.pw_uid)
gid = str(account.pw_gid)
if not all(value.isascii() and value.isdigit() for value in (uid, gid)):
    raise ValueError('Antivirus UID and GID must be decimal integers')
subprocess.run(
    [
        'docker', 'exec', '--user', f'{uid}:{gid}', 'lite-nas-antivirus',
        '/usr/bin/sudo', '-n', '/usr/bin/busctl', '--system', '--no-pager',
        'get-property', 'org.freedesktop.systemd1',
        '/org/freedesktop/systemd1/unit/lite_2dnas_2dantivirus_2dupdater_2eservice',
        'org.freedesktop.systemd1.Unit', 'ActiveState',
    ],
    check=True,
    stdout=subprocess.DEVNULL,
    stderr=subprocess.PIPE,
    text=True,
)
"""
    cli_client.execute(f"python3 -c {shlex.quote(script)}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Antivirus
def test_antivirus_container_mounts_host_system_bus(cli_client: CLIClient) -> None:
    """Test case: Antivirus has the host system bus socket mounted.

    Preparation:
    - The Antivirus service is running with its systemd unit installed.

    Action:
    - Inspect the Antivirus container's bind mounts.

    Expected result:
    - The host system bus socket is mounted at the standard path.
    """
    cli_client.execute("docker inspect --format='{{json .HostConfig.Binds}}' lite-nas-antivirus")
    cli_client.assert_output_contains("/run/dbus/system_bus_socket:/run/dbus/system_bus_socket")


@pytest.mark.infra
@pytest.mark.Antivirus
def test_antivirus_updater_sends_logs_to_journal(cli_client: CLIClient) -> None:
    """Test case: the updater ignores its configured file log and uses the journal.

    Preparation:
    - The Antivirus updater systemd unit is installed.

    Action:
    - Check its FreshClam arguments for the file-log override and stdout output.

    Expected result:
    - FreshClam writes operational output to the journal without opening a log under `/var/log`.
    """
    unit_file = "/etc/systemd/system/lite-nas-antivirus-updater.service"
    cli_client.execute(
        f"grep -Fq -- '--log=/dev/null' {unit_file} && " f"grep -Fq -- '--stdout' {unit_file}"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_service_reload_can_signal_the_container(cli_client: CLIClient) -> None:
    """Test case: The Nginx service can reload its containerized master process.

    Preparation:
    - The LiteNAS Nginx container is running under its enforced AppArmor profile.

    Action:
    - Request a systemd reload, which sends HUP to the container's Nginx process.

    Expected result:
    - The systemd reload succeeds without an AppArmor signal denial.
    """
    cli_client.execute("systemctl reload lite-nas-nginx.service")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_host_acl_allows_certificate_reads_and_log_writes(cli_client: CLIClient) -> None:
    """Test case: Nginx host identity can read TLS material and write its log files.

    Preparation:
    - The Nginx host identity, certificate ACLs, and dedicated log files are provisioned.

    Action:
    - Check traversal/read ACLs for certificates and ownership of both log files.

    Expected result:
    - The account can traverse certificate parents, read a certificate, and owns both logs.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-nginx)" && gid="$(id -g lite-nas-nginx)" && '
        'getfacl -cp /etc/lite-nas | grep -Fxq "user:lite-nas-nginx:--x" && '
        'getfacl -cp /etc/lite-nas/certificates | grep -Fxq "user:lite-nas-nginx:--x" && '
        "getfacl -cp /etc/lite-nas/certificates/nginx/moments.crt | "
        'grep -Fxq "user:lite-nas-nginx:r--" && '
        'setpriv --reuid="$uid" --regid="$gid" --clear-groups -- '
        "test -r /etc/lite-nas/certificates/nginx/moments.crt && "
        'test "$(stat -c %u:%g /var/log/lite-nas/nginx-access.log)" = "$uid:$gid" && '
        'test "$(stat -c %u:%g /var/log/lite-nas/nginx-error.log)" = "$uid:$gid"'
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_mounts_certificates_read_only_and_logs_writable(cli_client: CLIClient) -> None:
    """Test case: Nginx receives read-only TLS material and writable log mounts.

    Preparation:
    - The Nginx container service is running with its systemd unit installed.

    Action:
    - Inspect Docker bind-mount destinations and their read/write modes.

    Expected result:
    - The certificate directory is read-only and both dedicated log files are writable.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Destination}}={{.RW}};{{end}}' "
        "lite-nas-nginx"
    )
    cli_client.assert_output_contains("/etc/lite-nas/certificates/nginx=false")
    cli_client.assert_output_contains("/var/log/lite-nas/nginx-access.log=true")
    cli_client.assert_output_contains("/var/log/lite-nas/nginx-error.log=true")


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_uses_dedicated_host_log_paths(cli_client: CLIClient) -> None:
    """Test case: The active Nginx config avoids the unmounted package log paths.

    Preparation:
    - The Nginx host configuration has been installed.

    Action:
    - Read the configured error and access log destinations.

    Expected result:
    - Both logs use the dedicated host paths mounted writable by the service.
    """
    cli_client.execute(
        "grep -F 'error_log /var/log/lite-nas/nginx-error.log' /etc/nginx/nginx.conf && "
        "grep -F 'access_log /var/log/lite-nas/nginx-access.log' /etc/nginx/nginx.conf"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Nginx
def test_nginx_image_installs_the_ubuntu_package(cli_client: CLIClient) -> None:
    """Test case: Nginx is installed from the Ubuntu package in its LiteNAS image.

    Preparation:
    - The LiteNAS Nginx container has been started.

    Action:
    - Query dpkg status for the Nginx package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's Nginx
      package is installed.
    """
    cli_client.execute(
        f"docker run --rm --entrypoint=dpkg-query {_service_image('nginx')} "
        "-W -f='${db:Status-Abbrev}' nginx"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_container_mounts_its_host_log_file(cli_client: CLIClient) -> None:
    """Test case: Postfix writes its application log under the standard LiteNAS log path.

    Preparation:
    - The Postfix container service is running with its systemd unit installed.

    Action:
    - Query the container's bind mounts through Docker.

    Expected result:
    - `/var/log/lite-nas/postfix.log` is mounted at `/var/log/postfix.log`.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Source}}:{{.Destination}}{{end}}' "
        "lite-nas-postfix"
    )
    cli_client.assert_output_contains("/var/log/lite-nas/postfix.log:/var/log/postfix.log")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_image_installs_the_ubuntu_package(cli_client: CLIClient) -> None:
    """Test case: Postfix is installed from the Ubuntu package in its LiteNAS image.

    Preparation:
    - The LiteNAS Postfix container has been started.

    Action:
    - Query dpkg status for the Postfix package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's Postfix
      package is installed.
    """
    cli_client.execute(
        f"docker run --rm --entrypoint=dpkg-query {_service_image('postfix')} "
        "-W -f='${db:Status-Abbrev}' postfix"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.NATS
def test_nats_image_installs_the_ubuntu_package(cli_client: CLIClient) -> None:
    """Test case: NATS is installed from the Ubuntu package in its LiteNAS image.

    Preparation:
    - The LiteNAS NATS container has been started.

    Action:
    - Query dpkg status for the NATS server package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's NATS server
      package is installed.
    """
    cli_client.execute(
        f"docker run --rm --entrypoint=dpkg-query {_service_image('nats')} "
        "-W -f='${db:Status-Abbrev}' nats-server"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.ZFSManager
def test_zfs_manager_container_uses_its_host_service_uid_and_gid(
    cli_client: CLIClient,
) -> None:
    """Test case: ZFS Manager runs with its generated host service identity.

    Preparation:
    - The ZFS Manager container is running with its host service identity.

    Action:
    - Compare host account IDs with the configured container user.

    Expected result:
    - Docker runs with the numeric UID and GID of `lite-nas-zfs-manager`.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-zfs-manager)" && gid="$(id -g lite-nas-zfs-manager)" && '
        'container_user="$(docker inspect --format="{{.Config.User}}" lite-nas-zfs-manager)" && '
        'test "$container_user" = "$uid:$gid"'
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.ZFSManager
def test_zfs_manager_identity_environment_file_is_backed_up(cli_client: CLIClient) -> None:
    """Test case: ZFS Manager's host-specific identity mapping is restorable.

    Preparation:
    - LiteNAS backup/restore specifications are installed.

    Action:
    - Search the ZFS Manager backup specification for its identity environment file.

    Expected result:
    - `/etc/lite-nas/zfs-manager.env` is included in the backup target.
    """
    cli_client.execute(
        "grep -F 'path=/etc/lite-nas/zfs-manager.env' " "/etc/lite-nas/backup.d/zfs-manager.conf"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.ZFSMetrics
def test_zfs_metrics_container_uses_its_host_identity_and_groups(cli_client: CLIClient) -> None:
    """Test case: ZFS Metrics runs with its generated host user and required groups.

    Preparation:
    - The ZFS Metrics container is running with its generated environment file.

    Action:
    - Compare host IDs and the required configuration group ID with Docker's configuration.

    Expected result:
    - The container uses the service UID/GID and receives only the LiteNAS configuration group.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-zfs-metrics)" && gid="$(id -g lite-nas-zfs-metrics)" && '
        'config_gid="$(getent group lite-nas | cut -d: -f3)" && '
        'container_user="$(docker inspect --format="{{.Config.User}}" lite-nas-zfs-metrics)" && '
        'groups="$(docker inspect --format="{{json '
        '.HostConfig.GroupAdd}}" lite-nas-zfs-metrics)" && '
        'expected_groups="["$config_gid"]" && '
        'test "$container_user" = "$uid:$gid" && test "$groups" = "$expected_groups"'
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.ZFSMetrics
def test_zfs_metrics_container_is_read_only_unprivileged_and_confined(
    cli_client: CLIClient,
) -> None:
    """Test case: ZFS Metrics has no Linux capabilities and uses its AppArmor profile.

    Preparation:
    - The ZFS Metrics container is running under its systemd service.

    Action:
    - Inspect its configured capabilities, security options, and writable log mount.

    Expected result:
    - All capabilities are dropped, AppArmor/no-new-privileges are active, and only the log mount
      is writable.
    """
    cli_client.execute(
        "docker inspect --format='{{json .HostConfig.CapDrop}} {{json .HostConfig.SecurityOpt}} "
        "rootfs={{.HostConfig.ReadonlyRootfs}} {{json .HostConfig.Devices}} "
        "{{range .Mounts}}{{.Destination}}={{.RW}};{{end}}' lite-nas-zfs-metrics"
    )
    cli_client.assert_output_contains('"ALL"')
    cli_client.assert_output_contains("apparmor=lite-nas-zfs-metrics")
    cli_client.assert_output_contains("no-new-privileges")
    cli_client.assert_output_contains("rootfs=true")
    cli_client.assert_output_contains("/dev/zfs")
    cli_client.assert_output_contains("/var/log=true")


@pytest.mark.infra
@pytest.mark.ZFSMetrics
def test_zfs_metrics_environment_file_is_backed_up(cli_client: CLIClient) -> None:
    """Test case: ZFS Metrics host-specific IDs are included in backup/restore.

    Preparation:
    - LiteNAS backup/restore specifications are installed.

    Action:
    - Search the ZFS Metrics backup specification for its environment file.

    Expected result:
    - `/etc/lite-nas/zfs-metrics.env` is included in the backup target.
    """
    cli_client.execute(
        "grep -F 'path=/etc/lite-nas/zfs-metrics.env' " "/etc/lite-nas/backup.d/zfs-metrics.conf"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.parametrize(
    ("service", "package"),
    [
        pytest.param(
            "zfs-manager",
            "zfsutils-linux",
            marks=pytest.mark.ZFSManager,
            id="zfs-manager",
        ),
        pytest.param(
            "zfs-metrics",
            "zfsutils-linux",
            marks=pytest.mark.ZFSMetrics,
            id="zfs-metrics",
        ),
    ],
)
def test_zfs_service_images_include_shared_zfs_tools(
    cli_client: CLIClient,
    service: str,
    package: str,
) -> None:
    """Test case: both ZFS service images inherit the shared ZFS runtime tools.

    Preparation:
    - The ZFS Manager and ZFS Metrics containers have been started.

    Action:
    - Query the ZFS package status in the parametrized final image.

    Expected result:
    - The image contains the Ubuntu `zfsutils-linux` package.
    """
    cli_client.execute(
        f"docker run --rm --entrypoint=dpkg-query {_service_image(service)} "
        f"-W -f='${{db:Status-Abbrev}}' {package}"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.parametrize(
    ("service", "expected_user"),
    [
        pytest.param(
            "nginx",
            "10002:10002",
            marks=pytest.mark.Nginx,
            id="nginx",
        ),
        pytest.param(
            "nats",
            "100:101",
            marks=pytest.mark.NATS,
            id="nats",
        ),
        pytest.param(
            "postfix",
            "100:101",
            marks=pytest.mark.Postfix,
            id="postfix",
        ),
        pytest.param(
            "zfs-metrics",
            "10001:10001",
            marks=pytest.mark.ZFSMetrics,
            id="zfs-metrics",
        ),
        pytest.param(
            "zfs-manager",
            "10001:10001",
            marks=pytest.mark.ZFSManager,
            id="zfs-manager",
        ),
        pytest.param(
            "system-email-notifier",
            "10001:10001",
            marks=pytest.mark.SystemEmailNotifier,
            id="system-email-notifier",
        ),
        pytest.param(
            "security-email-notifier",
            "10001:10001",
            marks=pytest.mark.SecurityEmailNotifier,
            id="security-email-notifier",
        ),
        pytest.param(
            "system-logging-manager",
            "10001:10001",
            marks=pytest.mark.SystemLoggingManager,
            id="system-logging-manager",
        ),
        pytest.param(
            "security-logging-manager",
            "10001:10001",
            marks=pytest.mark.SecurityLoggingManager,
            id="security-logging-manager",
        ),
        pytest.param(
            "system-metrics",
            "10001:10001",
            marks=pytest.mark.SystemMetrics,
            id="system-metrics",
        ),
        pytest.param(
            "network-metrics",
            "10001:10001",
            marks=pytest.mark.NetworkMetrics,
            id="network-metrics",
        ),
        pytest.param(
            "log-analysis",
            "10001:10001",
            marks=pytest.mark.LogAnalysis,
            id="log-analysis",
        ),
        pytest.param(
            "network-security",
            "10001:10001",
            marks=pytest.mark.NetworkSecurity,
            id="network-security",
        ),
        pytest.param(
            "security-automation",
            "10001:10001",
            marks=pytest.mark.SecurityAutomation,
            id="security-automation",
        ),
        pytest.param(
            "operational-safety-automation",
            "10001:10001",
            marks=pytest.mark.OperationalSafetyAutomation,
            id="operational-safety-automation",
        ),
    ],
)
def test_service_images_default_to_non_root_numeric_users(
    cli_client: CLIClient,
    service: str,
    expected_user: str,
) -> None:
    """Test case: service images default to their non-root numeric accounts.

    Preparation:
    - The service container has been started from its current image.

    Action:
    - Inspect the configured default user for the parametrized service image.

    Expected result:
    - The image's configured UID/GID matches its dedicated unprivileged service account.
    """
    cli_client.execute(
        f"docker image inspect --format='{{{{.Config.User}}}}' {_service_image(service)}"
    )
    cli_client.assert_output_contains(expected_user)


@pytest.mark.infra
@pytest.mark.parametrize(
    ("env_name", "container_name", "host_user", "prefix"),
    [
        pytest.param(
            "web-gateway",
            "lite-nas-web-gateway",
            "lite-nas-web-gateway",
            "WEB_GATEWAY",
            marks=pytest.mark.WebGateway,
            id="web-gateway",
        ),
        pytest.param(
            "resources-monitor",
            "lite-nas-resources-monitor",
            "lite-nas-resources-monitor",
            "RESOURCES_MONITOR",
            marks=pytest.mark.ResourcesMonitor,
            id="resources-monitor",
        ),
        pytest.param(
            "system-email-notifier",
            "lite-nas-system-email-notifier",
            "lite-nas-sys-email-notifier",
            "SYSTEM_EMAIL_NOTIFIER",
            marks=pytest.mark.SystemEmailNotifier,
            id="system-email-notifier",
        ),
        pytest.param(
            "security-email-notifier",
            "lite-nas-security-email-notifier",
            "lite-nas-sec-email-notifier",
            "SECURITY_EMAIL_NOTIFIER",
            marks=pytest.mark.SecurityEmailNotifier,
            id="security-email-notifier",
        ),
        pytest.param(
            "system-logging-manager",
            "lite-nas-system-logging-manager",
            "lite-nas-sys-log-mgr",
            "SYSTEM_LOGGING_MANAGER",
            marks=pytest.mark.SystemLoggingManager,
            id="system-logging-manager",
        ),
        pytest.param(
            "security-logging-manager",
            "lite-nas-security-logging-manager",
            "lite-nas-sec-log-mgr",
            "SECURITY_LOGGING_MANAGER",
            marks=pytest.mark.SecurityLoggingManager,
            id="security-logging-manager",
        ),
        pytest.param(
            "system-metrics",
            "lite-nas-system-metrics",
            "lite-nas-system-metrics",
            "SYSTEM_METRICS",
            marks=pytest.mark.SystemMetrics,
            id="system-metrics",
        ),
        pytest.param(
            "network-metrics",
            "lite-nas-network-metrics",
            "lite-nas-network-metrics",
            "NETWORK_METRICS",
            marks=pytest.mark.NetworkMetrics,
            id="network-metrics",
        ),
        pytest.param(
            "log-analysis",
            "lite-nas-log-analysis",
            "lite-nas-log-analysis",
            "LOG_ANALYSIS",
            marks=pytest.mark.LogAnalysis,
            id="log-analysis",
        ),
        pytest.param(
            "network-security",
            "lite-nas-network-security",
            "lite-nas-network-security",
            "NETWORK_SECURITY",
            marks=pytest.mark.NetworkSecurity,
            id="network-security",
        ),
        pytest.param(
            "file-service",
            "lite-nas-file-service",
            "lite-nas-file-service",
            "FILE_SERVICE",
            marks=pytest.mark.FileService,
            id="file-service",
        ),
        pytest.param(
            "stream-service",
            "lite-nas-stream-service",
            "lite-nas-stream-service",
            "STREAM_SERVICE",
            marks=pytest.mark.StreamService,
            id="stream-service",
        ),
        pytest.param(
            "process-metrics",
            "lite-nas-process-metrics",
            "lite-nas-process-metrics",
            "PROCESS_METRICS",
            marks=pytest.mark.ProcessMetrics,
            id="process-metrics",
        ),
        pytest.param(
            "rbac-service",
            "lite-nas-rbac",
            "lite-nas-rbac",
            "RBAC",
            marks=pytest.mark.RBAC,
            id="rbac-service",
        ),
    ],
)
def test_container_identity_matches_host_service_account(
    cli_client: CLIClient, env_name: str, container_name: str, host_user: str, prefix: str
) -> None:
    """Test case: a running service container uses its generated host UID/GID mapping.

    Preparation:
    - The service account and container have been installed and started.

    Action:
    - Compare its host account and effective Docker user and supplementary groups.

    Expected result:
    - The container receives the host UID and primary GID, with supplementary
      groups drawn only from those assigned to its host service account.
    """
    script = """import grp, json, pwd, subprocess, sys
env_name, container_name, host_user, prefix = sys.argv[1:]
visible_env_files = subprocess.check_output(
    ['ls', '-1', '/etc/lite-nas'],
    text=True,
).splitlines()
assert f'{env_name}.env' in visible_env_files
account = pwd.getpwnam(host_user)
expected = f'{account.pw_uid}:{account.pw_gid}'
actual_user = subprocess.check_output(
    ['docker', 'inspect', '--format={{.Config.User}}', container_name],
    text=True,
).strip()
actual_groups = json.loads(subprocess.check_output(
    ['docker', 'inspect', '--format={{json .HostConfig.GroupAdd}}', container_name],
    text=True,
))
host_groups = {
    str(group.gr_gid)
    for group in grp.getgrall()
    if host_user in group.gr_mem and group.gr_gid != account.pw_gid
}
assert account.pw_uid != 0
assert expected == actual_user
assert set(actual_groups or []) <= host_groups
"""
    cli_client.execute(
        f"python3 -c {shlex.quote(script)} {shlex.quote(env_name)} "
        f"{shlex.quote(container_name)} {shlex.quote(host_user)} {shlex.quote(prefix)}"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.parametrize(
    "service",
    [
        pytest.param("web-gateway", marks=pytest.mark.WebGateway),
        pytest.param("resources-monitor", marks=pytest.mark.ResourcesMonitor),
        pytest.param("system-email-notifier", marks=pytest.mark.SystemEmailNotifier),
        pytest.param("security-email-notifier", marks=pytest.mark.SecurityEmailNotifier),
        pytest.param("system-logging-manager", marks=pytest.mark.SystemLoggingManager),
        pytest.param("security-logging-manager", marks=pytest.mark.SecurityLoggingManager),
        pytest.param("system-metrics", marks=pytest.mark.SystemMetrics),
        pytest.param("network-metrics", marks=pytest.mark.NetworkMetrics),
        pytest.param("log-analysis", marks=pytest.mark.LogAnalysis),
        pytest.param("network-security", marks=pytest.mark.NetworkSecurity),
    ],
)
def test_container_runtime_has_service_security_baseline(
    cli_client: CLIClient, service: str
) -> None:
    """Test case: each migrated service runs with confined, read-only privileges.

    Preparation:
    - The service container is running with its AppArmor profile loaded.

    Action:
    - Inspect root filesystem, capability, profile, and privilege settings.

    Expected result:
    - The root filesystem is read-only, all capabilities are dropped, and AppArmor and
      no-new-privileges are active.
    """
    cli_client.execute(
        "docker inspect --format='{{.HostConfig.ReadonlyRootfs}} "
        "{{json .HostConfig.CapDrop}} {{.AppArmorProfile}} "
        "{{json .HostConfig.SecurityOpt}}' "
        f"lite-nas-{service}"
    )
    cli_client.assert_output_contains("true")
    cli_client.assert_output_contains("ALL")
    cli_client.assert_output_contains(f"lite-nas-{service}")
    cli_client.assert_output_contains("no-new-privileges")


@pytest.mark.infra
@pytest.mark.NetworkSecurity
def test_network_security_uses_host_network_without_extra_mounts_or_capabilities(
    cli_client: CLIClient,
) -> None:
    """Test case: Network Security uses only its loopback network and scoped host files.

    Preparation:
    - Network Security is running from its packaged container under its AppArmor profile.

    Action:
    - Inspect Docker's network mode, capabilities, and bind-mount destinations.

    Expected result:
    - The container uses host networking, drops all capabilities, and mounts only
      its config, certificates, and individual log file.
    """
    script = """import json, subprocess
container = json.loads(subprocess.check_output(
    ['docker', 'inspect', 'lite-nas-network-security'], text=True
))[0]
mounts = {mount['Destination']: mount['RW'] for mount in container['Mounts']}
expected_mounts = {
    '/etc/lite-nas/network-security.conf': False,
    '/etc/lite-nas/certificates/transport/root-ca.crt': False,
    '/etc/lite-nas/certificates/transport/lite-nas-network-security': False,
    '/etc/lite-nas/certificates/identities/root-ca.crt': False,
    '/etc/lite-nas/certificates/identities/lite-nas-network-security': False,
    '/var/log/network-security.log': True,
}
assert (
    container['HostConfig']['NetworkMode'] == 'host'
    and container['HostConfig']['CapDrop'] == ['ALL']
    and mounts == expected_mounts
)
"""
    cli_client.execute(f"python3 -c {shlex.quote(script)}")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.parametrize(
    ("service", "host_path"),
    [
        pytest.param("system-metrics", "/proc", marks=pytest.mark.SystemMetrics),
        pytest.param("network-metrics", "/proc", marks=pytest.mark.NetworkMetrics),
        pytest.param("network-metrics", "/sys", marks=pytest.mark.NetworkMetrics),
    ],
)
def test_metrics_container_mounts_host_sources_read_only(
    cli_client: CLIClient, service: str, host_path: str
) -> None:
    """Test case: metrics services read only the host source trees they require.

    Preparation:
    - The metrics container is running with its host bind mounts.

    Action:
    - Inspect the bind mount for the parametrized host source.

    Expected result:
    - The source appears under `/mnt/host` and is not writable by the container.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Source}}:{{.Destination}}:{{.RW}} {{end}}' "
        f"lite-nas-{service}"
    )
    cli_client.assert_output_contains(f"{host_path}:/mnt/host{host_path}:false")


@pytest.mark.infra
@pytest.mark.parametrize(
    "service",
    [
        pytest.param("system-metrics", marks=pytest.mark.SystemMetrics),
        pytest.param("network-metrics", marks=pytest.mark.NetworkMetrics),
    ],
)
def test_metrics_config_selects_mounted_host_prefix(cli_client: CLIClient, service: str) -> None:
    """Test case: installed metrics configuration selects the mounted host namespace.

    Preparation:
    - A metrics service has been deployed with its host configuration.

    Action:
    - Read its configured host prefix.

    Expected result:
    - The collector uses `/mnt/host` rather than its container-local `/proc` or `/sys`.
    """
    cli_client.execute(f"grep -Fx 'host_prefix=/mnt/host' /etc/lite-nas/{service}.conf")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
def test_log_analysis_can_read_auth_identity_root_ca(cli_client: CLIClient) -> None:
    """Test case: Log Analysis can verify host auth identities without broad group access.

    Preparation:
    - The auth-identity root CA and Log Analysis host account have been provisioned.

    Action:
    - Inspect the certificate's service-specific ACL.

    Expected result:
    - The Log Analysis account has read-only access to the shared trust anchor.
    """
    cli_client.execute(
        "getfacl -cp /etc/lite-nas/certificates/identities/root-ca.crt | "
        "grep -Fxq 'user:lite-nas-log-analysis:r--'"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.NATS
def test_nats_container_mounts_its_host_log_file(cli_client: CLIClient) -> None:
    """Test case: NATS writes its application log under the standard LiteNAS log path.

    Preparation:
    - The NATS container service is running with its systemd unit installed.

    Action:
    - Query the container's bind mounts through Docker.

    Expected result:
    - `/var/log/lite-nas/nats-server.log` is mounted at `/var/log/nats-server.log`.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Source}}:{{.Destination}}{{end}}' "
        "lite-nas-nats"
    )
    cli_client.assert_output_contains("/var/log/lite-nas/nats-server.log:/var/log/nats-server.log")


@pytest.mark.infra
@pytest.mark.NATS
def test_nats_container_cpu_limit_is_two_cores(cli_client: CLIClient) -> None:
    """Test case: NATS has its intended 200% CPU ceiling.

    Preparation:
    - The NATS container service is running with its systemd unit installed.

    Action:
    - Query Docker's configured NanoCPUs value for the running container.

    Expected result:
    - Docker reports a limit of 2,000,000,000 NanoCPUs.
    """
    cli_client.execute("docker inspect --format='{{.HostConfig.NanoCpus}}' lite-nas-nats")
    cli_client.assert_output_contains("2000000000")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_container_cpu_limit_is_one_core(cli_client: CLIClient) -> None:
    """Test case: Postfix has its intended 100% CPU ceiling.

    Preparation:
    - The Postfix container service is running with its systemd unit installed.

    Action:
    - Query Docker's configured NanoCPUs value for the running container.

    Expected result:
    - Docker reports a limit of 1,000,000,000 NanoCPUs.
    """
    cli_client.execute("docker inspect --format='{{.HostConfig.NanoCpus}}' lite-nas-postfix")
    cli_client.assert_output_contains("1000000000")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_container_can_execute_its_shell(cli_client: CLIClient) -> None:
    """Test case: Postfix can run its shell while confined by AppArmor.

    Preparation:
    - The Postfix container service is running with its AppArmor profile applied.

    Action:
    - Execute dash inside the running Postfix container.

    Expected result:
    - The shell exits successfully, allowing Postfix maintenance scripts to run.
    """
    cli_client.execute("docker exec lite-nas-postfix /usr/bin/dash -c true")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_check_succeeds_under_apparmor(cli_client: CLIClient) -> None:
    """Test case: Postfix can validate its queue while confined by AppArmor.

    Preparation:
    - The Postfix container service is running with its AppArmor profile applied.

    Action:
    - Run Postfix's queue and configuration check inside the container.

    Expected result:
    - `postfix check` exits successfully without AppArmor-denied utility execution.
    """
    cli_client.execute("docker exec lite-nas-postfix /usr/sbin/postfix check")
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.LogAnalysis
def test_container_logs_are_rotated_daily_for_seven_days(cli_client: CLIClient) -> None:
    """Test case: Host logrotate retains LiteNAS application log files for seven days.

    Preparation:
    - LiteNAS host logrotate configuration has been installed.

    Action:
    - Read the LiteNAS application-log rule from the host logrotate configuration.

    Expected result:
    - The LiteNAS log rule runs daily and retains seven rotations with a seven-day maximum age.
    """
    cli_client.execute("grep -F -A9 '/var/log/lite-nas/*.log' /etc/logrotate.d/lite-nas")
    cli_client.assert_output_contains("daily")
    cli_client.assert_output_contains("rotate 7")
    cli_client.assert_output_contains("maxage 7")


@pytest.mark.infra
@pytest.mark.JournalManager
def test_host_journal_storage_modes_are_capped_at_fifty_mebibytes(cli_client: CLIClient) -> None:
    """Test case: Each host journald storage mode has a 50 MiB cap.

    Preparation:
    - LiteNAS host journald retention configuration has been installed.

    Action:
    - Read the size and file-duration limits from the LiteNAS journald drop-in.

    Expected result:
    - Persistent and runtime journal stores are each limited to 50 MiB and files rotate daily.
    """
    cli_client.execute(
        "grep -E '^(SystemMaxUse|RuntimeMaxUse|MaxFileSec)=' "
        "/etc/systemd/journald.conf.d/30-lite-nas-retention.conf"
    )
    cli_client.assert_output_contains("SystemMaxUse=50M")
    cli_client.assert_output_contains("RuntimeMaxUse=50M")
    cli_client.assert_output_contains("MaxFileSec=1day")
