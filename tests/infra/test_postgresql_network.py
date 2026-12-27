"""Connection boundaries for the opt-in PostgreSQL client bridge."""

import os
import shlex

import pytest
from hyperiontf import CLIClient

pytestmark = [
    pytest.mark.infra,
    pytest.mark.Docker,
    pytest.mark.NetworkSecurity,
    pytest.mark.skipif(
        os.getenv("LITE_NAS_TEST_POSTGRESQL_NETWORK") != "1",
        reason="Requires an opted-in PostgreSQL bridge and configured listeners.",
    ),
]


def _probe(cli_client: CLIClient, network: str, host: str, expected: int) -> None:
    """Probe the listener using the running server's locally available client image."""
    cli_client.execute(
        'image="$(docker container inspect --format "{{.Image}}" postgresql18)" && '
        "docker run --rm --pull=never --read-only --cap-drop=ALL "
        f"--network {shlex.quote(network)} --entrypoint pg_isready "
        f'"$image" -h {shlex.quote(host)} -p 5432 -t 3'
    )
    cli_client.assert_exit_code(expected)


@pytest.mark.parametrize(
    ("network", "host"),
    [
        pytest.param("lite-nas-postgresql", "172.30.85.1", id="private-bridge"),
        pytest.param("host", "127.0.0.1", id="localhost"),
    ],
)
def test_postgresql_accepts_connections_on_approved_paths(
    cli_client: CLIClient, network: str, host: str
) -> None:
    """Test case: PostgreSQL responds on an approved network path.

    Preparation:
    - Enable the private bridge and configure the existing PostgreSQL listeners.

    Action:
    - Start an ephemeral client on the selected approved network and probe port 5432.

    Expected result:
    - PostgreSQL reports that the listener is accepting connections.
    """
    _probe(cli_client, network, host, expected=0)


@pytest.mark.parametrize("network", ["bridge", "cloudflared-docker"])
def test_other_docker_bridges_cannot_reach_postgresql_gateway(
    cli_client: CLIClient, network: str
) -> None:
    """Test case: PostgreSQL's private listener stays isolated from other bridges.

    Preparation:
    - Keep the PostgreSQL private listener and both Docker networks running.

    Action:
    - Probe the PostgreSQL gateway from an ephemeral client on the unrelated bridge.

    Expected result:
    - The probe receives no response from PostgreSQL.
    """
    _probe(cli_client, network, "172.30.85.1", expected=2)
