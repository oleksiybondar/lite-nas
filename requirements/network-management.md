# Network management

The standalone UI provides searchable host inventory, an add dialog and
a delete confirmation for eligible entries. It serves route settings under Networking at
`/apps/network-management/routes/` and firewall settings at
`/apps/network-management/firewall/`. Both views use a live LiteNAS session
with the `sudo` role.

- List IPv4 and IPv6 routes in the main routing table. Add or delete static
  routes by destination CIDR, with a gateway or interface and an optional
  metric. Changes apply to the live routing table and are lost on reboot.
- View UFW status and configured user rules, including when UFW is inactive.
  Add or delete inbound allow, deny, or reject rules for a TCP or UDP port,
  with an optional source address or CIDR. Deletion uses the submitted rule
  specification. UFW persists changes in its host configuration.

## Build and deploy

The standard `scripts/build-all.sh` and `scripts/deploy-all.sh` flows build
and install both managers and the standalone Networking UI.

For a targeted deployment on an existing LiteNAS host, build with
`scripts/build-network-management.sh` and use
`sudo scripts/deploy-network-management.sh`. This installs the two Docker
images, host command services, and Nginx assets using the installed NATS
authorization and reloads Nginx. Each Docker container uses the standard 16 MiB memory limit and
its own mapped non-root account. Regenerate the per-host identity environment
files with the deployment script before starting services after cross-host
restore.

The containers bind the Unix socket directory and individual configuration,
certificate, and log paths. A dedicated systemd socket accepts connections
only from each service group and serializes that service's host commands.
Route commands run under the mapped account with host `CAP_NET_ADMIN`. UFW
expects UID 0. Its short-lived executor has only `CAP_NET_ADMIN` and
`CAP_NET_RAW`, with AppArmor limiting writable paths to UFW state, lock
files, and temporary files. The host command processes run in separate
systemd units.

## Web gateway integration

The UI uses `GET` and `POST` at `/api/networking/routes` and
`/api/firewall/rules`. The gateway maps them to `network-manager.rpc.routes` and
`firewall-manager.rpc.rules` respectively. A GET maps to `{"kind":"list"}`.
A POST carries `{"kind":"add","route":{...}}` or
`{"kind":"delete","rule":{...}}`, with the resource key determined by the
endpoint. Use the request fields defined in the shared Go contract. The
gateway adds `access_token` from the authenticated session to every RPC and
authorizes the `sudo` role. It wraps successful RPC responses in
`{"success":true,"data":{"completed":true,"output":"..."}}`. The output is
optional and populated for list operations. List replies also include structured
`entries` and, for UFW, a `firewall_status` of `active` or `inactive`. The
manager containers parse host CLI output and attach delete operands for
supported entries. Kernel- and DHCP-managed routes, multipath routes, and
UFW rules outside the supported inbound TCP/UDP form remain visible as
read-only entries. The gateway NATS principal has publish permission for the
two subjects.
