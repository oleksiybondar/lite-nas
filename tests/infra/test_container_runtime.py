"""System infrastructure tests for container logging and runtime policy."""

import pytest
from hyperiontf import CLIClient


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
    - Compare the environment-file IDs with the host account and container arguments.

    Expected result:
    - Both IDs match the host account and are passed to `setpriv` for Nginx.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-nginx)" && gid="$(id -g lite-nas-nginx)" && '
        ". /etc/lite-nas/nginx.env && "
        'test "$NGINX_UID" = "$uid" && test "$NGINX_GID" = "$gid" && '
        "args=\"$(docker inspect --format='{{json .Args}}' lite-nas-nginx)\" && "
        'case "$args" in *"--reuid=$uid"*"--regid=$gid"*) ;; *) exit 1 ;; esac'
    )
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
        'getfacl -cp /etc/lite-nas | grep -Fxq "user:lite-nas-nginx:--x" && '
        'getfacl -cp /etc/lite-nas/certificates | grep -Fxq "user:lite-nas-nginx:--x" && '
        "getfacl -cp /etc/lite-nas/certificates/nginx/moments.crt | "
        'grep -Fxq "user:lite-nas-nginx:r--" && '
        'uid="$(id -u lite-nas-nginx)" && gid="$(id -g lite-nas-nginx)" && '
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
    - The LiteNAS Nginx image has been built and is available to Docker.

    Action:
    - Query dpkg status for the Nginx package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's Nginx
      package is installed.
    """
    cli_client.execute(
        "docker run --rm --entrypoint=dpkg-query lite-nas/nginx:local "
        "-W -f='${db:Status-Abbrev}' nginx"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_container_mounts_its_host_log_directory(cli_client: CLIClient) -> None:
    """Test case: Postfix writes its application log to its dedicated host directory.

    Preparation:
    - The Postfix container service is running with its systemd unit installed.

    Action:
    - Query the container's bind mounts through Docker.

    Expected result:
    - `/var/log/container-logs/lite-nas-postfix` is mounted at `/var/logs`.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Source}}:{{.Destination}}{{end}}' "
        "lite-nas-postfix"
    )
    cli_client.assert_output_contains("/var/log/container-logs/lite-nas-postfix:/var/logs")


@pytest.mark.infra
@pytest.mark.Postfix
def test_postfix_image_installs_the_ubuntu_package(cli_client: CLIClient) -> None:
    """Test case: Postfix is installed from the Ubuntu package in its LiteNAS image.

    Preparation:
    - The LiteNAS Postfix image has been built and is available to Docker.

    Action:
    - Query dpkg status for the Postfix package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's Postfix
      package is installed.
    """
    cli_client.execute(
        "docker run --rm --entrypoint=dpkg-query lite-nas/postfix:local "
        "-W -f='${db:Status-Abbrev}' postfix"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.NATS
def test_nats_image_installs_the_ubuntu_package(cli_client: CLIClient) -> None:
    """Test case: NATS is installed from the Ubuntu package in its LiteNAS image.

    Preparation:
    - The LiteNAS NATS image has been built and is available to Docker.

    Action:
    - Query dpkg status for the NATS server package in a temporary container.

    Expected result:
    - The package status begins with `ii`, indicating that Ubuntu's NATS server
      package is installed.
    """
    cli_client.execute(
        "docker run --rm --entrypoint=dpkg-query lite-nas/nats:local "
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
    - The ZFS Manager container is running with its host identity environment file.

    Action:
    - Compare the environment-file IDs with the host account and configured container user.

    Expected result:
    - The environment IDs match `lite-nas-zfs-manager` and Docker runs with those numeric IDs.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-zfs-manager)" && gid="$(id -g lite-nas-zfs-manager)" && '
        ". /etc/lite-nas/zfs-manager.env && "
        'test "$ZFS_MANAGER_UID" = "$uid" && test "$ZFS_MANAGER_GID" = "$gid" && '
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
    - Compare host IDs and the required configuration group ID with the container configuration.

    Expected result:
    - The container uses the service UID/GID and receives only the LiteNAS configuration group.
    """
    cli_client.execute(
        'uid="$(id -u lite-nas-zfs-metrics)" && gid="$(id -g lite-nas-zfs-metrics)" && '
        'config_gid="$(getent group lite-nas | cut -d: -f3)" && '
        ". /etc/lite-nas/zfs-metrics.env && "
        'test "$ZFS_METRICS_UID" = "$uid" && test "$ZFS_METRICS_GID" = "$gid" && '
        'test "$ZFS_METRICS_LITE_NAS_GID" = "$config_gid" && '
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
    cli_client.assert_output_contains("/var/logs=true")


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
    ("image", "package"),
    [
        pytest.param(
            "lite-nas/zfs-manager:local",
            "zfsutils-linux",
            marks=pytest.mark.ZFSManager,
            id="zfs-manager",
        ),
        pytest.param(
            "lite-nas/zfs-metrics:local",
            "zfsutils-linux",
            marks=pytest.mark.ZFSMetrics,
            id="zfs-metrics",
        ),
    ],
)
def test_zfs_service_images_include_shared_zfs_tools(
    cli_client: CLIClient,
    image: str,
    package: str,
) -> None:
    """Test case: both ZFS service images inherit the shared ZFS runtime tools.

    Preparation:
    - ZFS Manager and ZFS Metrics images have been built and are available to Docker.

    Action:
    - Query the ZFS package status in the parametrized final image.

    Expected result:
    - The image contains the Ubuntu `zfsutils-linux` package.
    """
    cli_client.execute(
        f"docker run --rm --entrypoint=dpkg-query {image} -W -f='${{db:Status-Abbrev}}' {package}"
    )
    cli_client.assert_exit_code(0)
    cli_client.assert_output_contains("ii")


@pytest.mark.infra
@pytest.mark.parametrize(
    ("image", "expected_user"),
    [
        pytest.param(
            "lite-nas/nginx:local",
            "10002:10002",
            marks=pytest.mark.Nginx,
            id="nginx",
        ),
        pytest.param(
            "lite-nas/nats:local",
            "100:101",
            marks=pytest.mark.NATS,
            id="nats",
        ),
        pytest.param(
            "lite-nas/postfix:local",
            "100:101",
            marks=pytest.mark.Postfix,
            id="postfix",
        ),
        pytest.param(
            "lite-nas/zfs-metrics:local",
            "10001:10001",
            marks=pytest.mark.ZFSMetrics,
            id="zfs-metrics",
        ),
        pytest.param(
            "lite-nas/zfs-manager:local",
            "10001:10001",
            marks=pytest.mark.ZFSManager,
            id="zfs-manager",
        ),
    ],
)
def test_service_images_default_to_non_root_numeric_users(
    cli_client: CLIClient,
    image: str,
    expected_user: str,
) -> None:
    """Test case: service images default to their non-root numeric accounts.

    Preparation:
    - The LiteNAS Nginx, NATS, Postfix, ZFS Manager, and ZFS Metrics images have been built and
      are available to Docker.

    Action:
    - Inspect the configured default user for the parametrized service image.

    Expected result:
    - The image's configured UID/GID matches its dedicated unprivileged service account.
    """
    cli_client.execute(f"docker image inspect --format='{{{{.Config.User}}}}' {image}")
    cli_client.assert_output_contains(expected_user)


@pytest.mark.infra
@pytest.mark.NATS
def test_nats_container_mounts_its_host_log_directory(cli_client: CLIClient) -> None:
    """Test case: NATS writes its application log to its dedicated host directory.

    Preparation:
    - The NATS container service is running with its systemd unit installed.

    Action:
    - Query the container's bind mounts through Docker.

    Expected result:
    - `/var/log/container-logs/lite-nas-nats` is mounted at `/var/logs`.
    """
    cli_client.execute(
        "docker inspect --format='{{range .Mounts}}{{.Source}}:{{.Destination}}{{end}}' "
        "lite-nas-nats"
    )
    cli_client.assert_output_contains("/var/log/container-logs/lite-nas-nats:/var/logs")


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
    """Test case: Host logrotate retains container log files for at most seven days.

    Preparation:
    - LiteNAS host logrotate configuration has been installed.

    Action:
    - Read the container-log rule from the host logrotate configuration.

    Expected result:
    - The container log rule runs daily and retains seven rotations with a seven-day maximum age.
    """
    cli_client.execute("grep -F -A9 '/var/log/container-logs/*/*.log' /etc/logrotate.d/lite-nas")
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
