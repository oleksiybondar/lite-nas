# Docker Manager

- `docker-manager/FR-001`: List all running and stopped Docker containers over authenticated NATS RPC and the admin
  gateway.
- `docker-manager/FR-002`: List all Docker images, including untagged and intermediate images, and identify images
  referenced by any container.
- `docker-manager/FR-003`: Start and stop containers and remove stopped containers by full ID. Do not force removal or
  delete volumes.
- `docker-manager/FR-004`: Remove an image by full sha256 ID only when no container references it. Do not force removal
  or prune parent images.
- `docker-manager/FR-005`: Mark LiteNAS images and containers in the inventory using the explicit
  `org.lite-nas.origin=lite-nas` Docker label.
- `docker-manager/FR-006`: Show Docker-reported uptime for running containers and human-readable image size in
  service-style inventory cards with accessible icon actions. Filter the loaded inventory in memory and provide an
  icon refresh control.
- `docker-manager/FR-007`: Allow authorized users to prune stopped containers and all images unused by containers,
  separately or together, with confirmation before cleanup. Keep Docker volumes.
- `docker-manager/FR-008`: Allow authorized users to create and start a detached container from a local or public image
  reference, with optional name, command arguments, environment, ports, mounts, restart policy, and TTY/stdin settings.
  Pull a missing image before creation and validate every setting at the browser, HTTP, and NATS boundaries.
- `docker-manager/FR-009`: On inventory load and refresh, show per-container CPU usage (100% per fully used logical
  CPU), RAM usage excluding inactive file cache, and swap usage for running and paused containers. Read cgroup v2
  accounting and show unavailable counters separately from zero usage.
- `docker-manager/FR-010`: List Docker networks with their name, driver, scope, and configured subnets. Allow authorized
  users to prune Docker networks unused by containers, with confirmation before cleanup.
- `docker-manager/SR-001`: Permit only access tokens with a live `sudo` or `docker` host group claim. Validate the same
  rule in the gateway and UI.
- `docker-manager/SR-002`: Reject malformed NATS payloads and invalid object IDs before any Docker operation. Bound
  the operation queue and Docker response size.
- `docker-manager/IR-001`: Run in one Docker container under systemd and AppArmor with the dedicated host service UID,
  primary GID, and only the supplementary groups required by its mounts. Mount `/var/run/docker.sock` so the service can
  call the local Docker Engine API. Access to that socket grants control of the host daemon and is an intentional,
  high-privilege exception; do not expose it to other service containers. Mount the service config, transport trust and
  client identity, and token-verification certificate read-only. Mount only its writable
  `/var/log/lite-nas/docker-manager.log` host file for application logs. Execute the binary installed in the image.
  Use the host user namespace so its numeric service UID/GID and `docker` GID
  match host socket and log-file permissions.
- `docker-manager/IR-004`: Run the image's application in the foreground as the container's main process, forwarding
  its output and exit status through attached `docker run` to systemd. Preserve a non-root image default.
- `docker-manager/IR-002`: Include the service in local build, deploy, and test flows.
- `docker-manager/IR-003`: Build the Docker UI as an independent same-origin app, embed it in the admin panel, and route
  its API calls through the web gateway.
