"""System infrastructure tests for retired host services replaced by containers."""

import pytest
from hyperiontf import CLIClient

LEGACY_PACKAGE_CASES = [
    pytest.param(
        ("nginx", "nginx-common", "nginx-core", "nginx-full", "nginx-light", "nginx-extras"),
        marks=pytest.mark.Nginx,
        id="nginx",
    ),
    pytest.param(("nats-server",), marks=pytest.mark.NATS, id="nats"),
    pytest.param(("postfix",), marks=pytest.mark.Postfix, id="postfix"),
]


@pytest.mark.infra
@pytest.mark.parametrize("packages", LEGACY_PACKAGE_CASES)
def test_containerized_services_do_not_leave_host_packages_installed(
    cli_client: CLIClient,
    packages: tuple[str, ...],
) -> None:
    """Test case: containerized services no longer have their legacy host packages.

    Preparation:
    - LiteNAS deployment has completed on a Debian or Ubuntu host.

    Action:
    - Query dpkg for each legacy package, excluding Ubuntu Core installations.

    Expected result:
    - None of the listed service packages remains installed, unless this is Ubuntu Core.
    """
    package_list = " ".join(packages)
    cli_client.execute(
        "if ( . /etc/os-release 2>/dev/null; "
        '[ "${ID:-}" = ubuntu-core ] || [ "${VARIANT_ID:-}" = core ] || '
        '[ "${VARIANT:-}" = "Ubuntu Core" ]) || '
        "dpkg-query -W -f='${db:Status-Abbrev}' ubuntu-core 2>/dev/null | grep -q '^ii'; "
        "then exit 0; fi; "
        f"for package in {package_list}; do "
        'if dpkg-query -W -f=\'${db:Status-Abbrev}\' "$package" 2>/dev/null | grep -q "^ii"; '
        "then exit 1; fi; done"
    )
    cli_client.assert_exit_code(0)


@pytest.mark.infra
@pytest.mark.AppArmor
@pytest.mark.Nginx
@pytest.mark.Postfix
def test_retired_host_service_apparmor_profiles_are_removed(cli_client: CLIClient) -> None:
    """Test case: obsolete package AppArmor profiles are not left behind.

    Preparation:
    - LiteNAS deployment has completed on a non-Ubuntu-Core host.

    Action:
    - Check the old host Nginx and Postfix profile paths.

    Expected result:
    - Both obsolete profile files are absent.
    """
    cli_client.execute(
        "if ( . /etc/os-release 2>/dev/null; "
        '[ "${ID:-}" = ubuntu-core ] || [ "${VARIANT_ID:-}" = core ] || '
        '[ "${VARIANT:-}" = "Ubuntu Core" ]) || '
        "dpkg-query -W -f='${db:Status-Abbrev}' ubuntu-core 2>/dev/null | grep -q '^ii'; "
        "then exit 0; fi; "
        "test ! -e /etc/apparmor.d/usr.sbin.nginx && "
        "test ! -e /etc/apparmor.d/usr.lib.postfix.sbin"
    )
    cli_client.assert_exit_code(0)
