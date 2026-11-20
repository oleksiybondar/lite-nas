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
- `docker-manager/SR-001`: Permit only access tokens with a live `sudo` or `docker` host group claim. Validate the same
  rule in the gateway and UI.
- `docker-manager/SR-002`: Reject malformed NATS payloads and invalid object IDs before any Docker operation. Bound
  the operation queue and Docker response size.
- `docker-manager/IR-001`: Run in one Docker container under systemd and AppArmor, mount the Docker socket, and map the
  host `docker` group GID into the container.
- `docker-manager/IR-002`: Include the service in local build, deploy, and test flows.
- `docker-manager/IR-003`: Build the Docker UI as an independent same-origin app, embed it in the admin panel, and route
  its API calls through the web gateway.
