#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/normalize-etc-permissions.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/restart-affected-services.sh"

nats_certificate_dir="${LITE_NAS_NATS_CERTIFICATE_DIR:-/etc/nats-server/certificates}"
litenas_config_dir="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
litenas_certificates_dir="${LITE_NAS_CERTIFICATES_DIR:-$litenas_config_dir/certificates}"
litenas_transport_certificates_dir="${LITE_NAS_TRANSPORT_CERTIFICATE_DIR:-$litenas_certificates_dir/transport}"
litenas_group="${LITE_NAS_GROUP:-lite-nas}"
service_admin_group="${LITE_NAS_SERVICE_ADMIN_GROUP:-lite-nas-svc-adm}"
zfs_admin_group="${LITE_NAS_ZFS_ADMIN_GROUP:-zfs-adm}"
cli_certificate_user="${LITE_NAS_SYSTEM_METRICS_CLI_CERT_USER:-lite-nas-system-metrics-cli}"
cli_access_group="${LITE_NAS_SYSTEM_METRICS_CLI_ACCESS_GROUP:-users}"
network_cli_certificate_user="${LITE_NAS_NETWORK_METRICS_CLI_CERT_USER:-lite-nas-network-metrics-cli}"
network_cli_access_group="${LITE_NAS_NETWORK_METRICS_CLI_ACCESS_GROUP:-users}"
zfs_cli_certificate_user="${LITE_NAS_ZFS_METRICS_CLI_CERT_USER:-lite-nas-zfs-metrics-cli}"
zfs_cli_access_group="${LITE_NAS_ZFS_METRICS_CLI_ACCESS_GROUP:-users}"
system_logging_manager_cli_certificate_user="${LITE_NAS_SYSTEM_LOGGING_MANAGER_CLI_CERT_USER:-lite-nas-sys-log-mgr-cli}"
system_logging_manager_cli_access_group="${LITE_NAS_SYSTEM_LOGGING_MANAGER_CLI_ACCESS_GROUP:-lite-nas-operator}"
security_logging_manager_cli_certificate_user="${LITE_NAS_SECURITY_LOGGING_MANAGER_CLI_CERT_USER:-lite-nas-sec-log-mgr-cli}"
security_logging_manager_cli_access_group="${LITE_NAS_SECURITY_LOGGING_MANAGER_CLI_ACCESS_GROUP:-lite-nas-security}"
security_automation_cli_certificate_user="${LITE_NAS_SECURITY_AUTOMATION_CLI_CERT_USER:-lite-nas-security-automation-cli}"
security_automation_cli_access_group="${LITE_NAS_SECURITY_AUTOMATION_CLI_ACCESS_GROUP:-lite-nas-security}"
certificate_days="${LITE_NAS_CERTIFICATE_DAYS:-825}"
root_ca_days="${LITE_NAS_ROOT_CA_DAYS:-3650}"
server_common_name="${LITE_NAS_NATS_SERVER_COMMON_NAME:-lite-nas-nats-server}"
server_alt_names="${LITE_NAS_NATS_SERVER_ALT_NAMES:-DNS:localhost,DNS:lite-nas,DNS:lite-nas.local,IP:127.0.0.1}"

nats_bridge_names=(lite-nas-nats lite-nas-nats-operational lite-nas-nats-security lite-nas-nats-ai lite-nas-nats-moments)
for bridge_name in "${nats_bridge_names[@]}"; do
	server_alt_names+=",DNS:$bridge_name"
done
certificate_role=

read -r -a certificate_users <<<"${LITE_NAS_NATS_CERT_USERS:-lite-nas-network-manager lite-nas-firewall-manager lite-nas-docker-manager lite-nas-zfs-manager lite-nas-users-manager lite-nas-backup-restore lite-nas-backup-restore-cli lite-nas-system-metrics lite-nas-network-metrics lite-nas-sensor-monitor lite-nas-process-metrics lite-nas-disk-metrics lite-nas-service-metrics lite-nas-session-manager lite-nas-zfs-metrics lite-nas-zfs-metrics-cli lite-nas-system-metrics-cli lite-nas-network-metrics-cli lite-nas-sys-log-mgr lite-nas-sec-log-mgr lite-nas-sys-log-mgr-cli lite-nas-sec-log-mgr-cli lite-nas-sys-email-notifier lite-nas-sec-email-notifier lite-nas-web-gateway lite-nas-moments lite-nas-moments-media-processor lite-nas-moments-captions lite-nas-moments-vectors lite-nas-moments-translate lite-nas-auth-service lite-nas-resources-monitor lite-nas-integrity lite-nas-mount-monitor lite-nas-antivirus lite-nas-system-service-monitor lite-nas-service-watchdog lite-nas-log-analysis lite-nas-network-security lite-nas-security-automation lite-nas-ops-automation lite-nas-security-automation-cli lite-nas-rbac-service lite-nas-file-service lite-nas-stream-service lite-nas-journal-manager}"
rotate_only_if_missing=0
restart_services=1

usage() {
	cat <<'MSG'
Usage: scripts/rotate-nats-certificates.sh [options]

Options:
  --user NAME  Add a NATS client certificate user. May be repeated.
  --role ROLE  Issue only bridge credentials for explicitly selected users.
               Roles are operational, security, and ai.
  --if-missing Rotate only when one or more expected certificates are missing.
  --no-restart Rotate certificates without restarting affected services.
  -h, --help   Show this help.

Environment:
  LITE_NAS_NATS_CERT_USERS         Space-separated users when --user is not set.
  LITE_NAS_TRANSPORT_CERTIFICATE_DIR
                                   Directory for LiteNAS transport client certs.
                                   Default: /etc/lite-nas/certificates/transport.
  LITE_NAS_GROUP                   Local shared group for /etc/lite-nas. Default: lite-nas.
  LITE_NAS_SYSTEM_METRICS_CLI_ACCESS_GROUP
                                   Group allowed to read CLI config/cert material.
                                   Default: users.
  LITE_NAS_CERTIFICATE_DAYS        Leaf certificate validity days. Default: 825.
  LITE_NAS_ROOT_CA_DAYS            Root CA validity days. Default: 3650.
  LITE_NAS_NATS_SERVER_ALT_NAMES   OpenSSL SAN list for the NATS server cert.
MSG
}

cli_certificate_users=()
while [ "$#" -gt 0 ]; do
	case "$1" in
	--user)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --user"
			usage >&2
			exit 2
		fi
		cli_certificate_users+=("$2")
		shift 2
		;;
	--role)
		case "${2:-}" in
		operational | security | ai) certificate_role="$2" ;;
		*)
			log.error "Expected --role operational, security, or ai"
			exit 2
			;;
		esac
		shift 2
		;;
	--if-missing)
		rotate_only_if_missing=1
		shift
		;;
	--no-restart)
		restart_services=0
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $1"
		usage >&2
		exit 2
		;;
	esac
done

if [ "${#cli_certificate_users[@]}" -gt 0 ]; then
	certificate_users=("${cli_certificate_users[@]}")
fi

if [ -n "$certificate_role" ] && [ "${#cli_certificate_users[@]}" -eq 0 ]; then
	log.error "--role requires at least one --user"
	exit 2
fi

sudo.guard.requireRoot "scripts/rotate-nats-certificates.sh"

for tool in openssl getent grep groupadd chown chmod find install; do
	log.requireCommand "$tool" "Install required runtime tooling and retry."
done

ensure_litenas_groups() {
	local certificate_user

	deploy.ensureSystemGroup "$litenas_group" "system group"
	deploy.ensureSystemGroup "$service_admin_group" "LiteNAS service admin group"
	deploy.ensureSystemGroup "$zfs_admin_group" "ZFS admin group"
	deploy.ensureSystemGroup "$cli_access_group" "CLI access group"
	deploy.ensureSystemGroup "$network_cli_access_group" "CLI access group"
	deploy.ensureSystemGroup "$zfs_cli_access_group" "CLI access group"
	deploy.ensureSystemGroup "$system_logging_manager_cli_access_group" "CLI access group"
	deploy.ensureSystemGroup "$security_logging_manager_cli_access_group" "CLI access group"
	deploy.ensureSystemGroup "$security_automation_cli_access_group" "CLI access group"

	for certificate_user in "${certificate_users[@]}"; do
		deploy.ensureSystemGroup "$certificate_user" "service group"
	done
}

ensure_directories() {
	install -d -m 0750 "$nats_certificate_dir"
	install -d -m 0711 -o root -g "$litenas_group" "$litenas_config_dir"
	install -d -m 0711 -o root -g "$litenas_group" "$litenas_certificates_dir"
	install -d -m 0711 -o root -g "$litenas_group" "$litenas_transport_certificates_dir"

	for certificate_user in "${certificate_users[@]}"; do
		install -d -m 0750 -o root -g "$certificate_user" "$litenas_transport_certificates_dir/$certificate_user"
	done
}

root_ca_has_signing_key_usage() {
	local ca_certificate="$1"
	openssl x509 -in "$ca_certificate" -noout -ext keyUsage 2>/dev/null | grep -Fq "Certificate Sign"
}

client_certificate_matches_identity() {
	local certificate_user="$1"
	local certificate_file="$litenas_transport_certificates_dir/${certificate_user}/client.crt"

	if [ ! -f "$certificate_file" ]; then
		return 1
	fi

	if openssl x509 -in "$certificate_file" -noout -ext subjectAltName 2>/dev/null | grep -F "DNS:$certificate_user" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Client certificate is missing expected SAN mapping: $certificate_user"
	return 1
}

# Existing server certificates must cover the shared listener's Docker aliases.
server_certificate_has_bridge_names() {
	local name
	for name in "${nats_bridge_names[@]}"; do
		openssl verify -CAfile "$nats_certificate_dir/root-ca.crt" -verify_hostname "$name" \
			"$nats_certificate_dir/server.crt" >/dev/null 2>&1 || return 1
	done
}

required_certificates_are_current() {
	local certificate_user
	local required_files=(
		"$nats_certificate_dir/root-ca.key"
		"$nats_certificate_dir/root-ca.crt"
		"$nats_certificate_dir/server.key"
		"$nats_certificate_dir/server.crt"
		"$litenas_transport_certificates_dir/root-ca.crt"
	)

	for certificate_user in "${certificate_users[@]}"; do
		required_files+=(
			"$litenas_transport_certificates_dir/${certificate_user}/client.key"
			"$litenas_transport_certificates_dir/${certificate_user}/client.crt"
		)
	done

	for required_file in "${required_files[@]}"; do
		if [ ! -f "$required_file" ]; then
			log.info "Missing certificate asset: $required_file"
			return 1
		fi
	done
	server_certificate_has_bridge_names || return 1
	if ! root_ca_has_signing_key_usage "$nats_certificate_dir/root-ca.crt"; then
		log.info "NATS root CA is missing the keyCertSign key usage extension."
		return 1
	fi

	for certificate_user in "${certificate_users[@]}"; do
		if ! client_certificate_matches_identity "$certificate_user"; then
			return 1
		fi
	done

	return 0
}

create_root_ca_if_missing() {
	local ca_key="$nats_certificate_dir/root-ca.key"
	local ca_certificate="$nats_certificate_dir/root-ca.crt"
	local temporary_certificate

	if [ -f "$ca_key" ] && [ -f "$ca_certificate" ]; then
		if root_ca_has_signing_key_usage "$ca_certificate"; then
			log.info "Root CA already exists with required key usage; keeping existing CA."
			return
		fi
		log.info "Repairing root CA certificate extensions with the existing CA key."
	else
		log.info "Creating NATS root CA certificate."
	fi

	temporary_certificate="$(mktemp "$nats_certificate_dir/root-ca.crt.XXXXXX")"
	if [ -f "$ca_key" ]; then
		if ! command.quietStderrUnlessFailure openssl req \
			-x509 \
			-new \
			-key "$ca_key" \
			-sha256 \
			-days "$root_ca_days" \
			-out "$temporary_certificate" \
			-subj "/CN=LiteNAS NATS Root CA" \
			-addext "basicConstraints=critical,CA:TRUE" \
			-addext "keyUsage=critical,keyCertSign,cRLSign"; then
			rm -f -- "$temporary_certificate"
			return 1
		fi
	else
		if ! command.quietStderrUnlessFailure openssl req \
			-x509 \
			-newkey rsa:4096 \
			-sha256 \
			-days "$root_ca_days" \
			-nodes \
			-keyout "$ca_key" \
			-out "$temporary_certificate" \
			-subj "/CN=LiteNAS NATS Root CA" \
			-addext "basicConstraints=critical,CA:TRUE" \
			-addext "keyUsage=critical,keyCertSign,cRLSign"; then
			rm -f -- "$temporary_certificate"
			return 1
		fi
	fi

	mv -f -- "$temporary_certificate" "$ca_certificate"
}

publish_client_ca_certificate() {
	local source_ca="$nats_certificate_dir/root-ca.crt"
	local target_ca="$litenas_transport_certificates_dir/root-ca.crt"

	install -m 0640 -o root -g "$litenas_group" "$source_ca" "$target_ca"
}

create_signed_certificate() {
	local common_name="$1"
	local certificate_dir="$2"
	local basename="$3"
	local extension_file="$4"
	local ca_key="$nats_certificate_dir/root-ca.key"
	local ca_certificate="$nats_certificate_dir/root-ca.crt"
	local key_file="$certificate_dir/$basename.key"
	local csr_file="$certificate_dir/$basename.csr"
	local certificate_file="$certificate_dir/$basename.crt"

	command.quietStderrUnlessFailure openssl req \
		-newkey rsa:4096 \
		-nodes \
		-keyout "$key_file" \
		-out "$csr_file" \
		-subj "/CN=$common_name"

	command.quietStderrUnlessFailure openssl x509 \
		-req \
		-in "$csr_file" \
		-CA "$ca_certificate" \
		-CAkey "$ca_key" \
		-CAcreateserial \
		-out "$certificate_file" \
		-days "$certificate_days" \
		-sha256 \
		-extfile "$extension_file"

	rm -f "$csr_file"
}

rotate_server_certificate() {
	local extension_file
	extension_file="$(mktemp)"

	cat >"$extension_file" <<EOF
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = $server_alt_names
EOF

	log.info "Rotating NATS server certificate."
	create_signed_certificate "$server_common_name" "$nats_certificate_dir" "server" "$extension_file"
	rm -f "$extension_file"
}

# Grant each bridge client its own account identity and per-service key directory.
rotate_role_client_certificates() (
	local account_config="$nats_certificate_dir/../accounts/$certificate_role.conf"
	local roles_dir="$litenas_certificates_dir/nats-roles"
	local certificate_user identity directory extension_file
	for certificate_user in "${certificate_users[@]}"; do
		identity="$certificate_user.$certificate_role.nats.lite-nas"
		if [[ ! "$certificate_user" =~ ^[a-z0-9][a-z0-9-]*$ ]] ||
			! grep -Fq "user: \"$identity\"" "$account_config"; then
			log.error "No $certificate_role NATS account entry for $certificate_user"
			return 1
		fi
	done
	# Bridge clients use the same trust root as the host clients.
	[ -f "$nats_certificate_dir/root-ca.key" ] && [ -f "$nats_certificate_dir/root-ca.crt" ] || {
		log.error "Deploy the shared NATS certificate authority before issuing bridge credentials."
		return 1
	}
	install -d -m 0711 -o root -g root "$roles_dir" "$roles_dir/$certificate_role"
	extension_file="$(mktemp)"
	trap 'rm -f -- "$extension_file"' EXIT
	cat >"$extension_file" <<'EOF'
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = clientAuth
subjectAltName = DNS:${ENV::LITE_NAS_CERTIFICATE_USER}
EOF
	for certificate_user in "${certificate_users[@]}"; do
		identity="$certificate_user.$certificate_role.nats.lite-nas"
		directory="$roles_dir/$certificate_role/$certificate_user"
		deploy.ensureSystemGroup "$certificate_user" "service group"
		install -d -m 0750 -o root -g "$certificate_user" "$directory"
		if [ "$rotate_only_if_missing" -eq 1 ] && [ -f "$directory/client.key" ] &&
			openssl verify -CAfile "$nats_certificate_dir/root-ca.crt" -purpose sslclient \
				-verify_hostname "$identity" "$directory/client.crt" >/dev/null 2>&1; then
			continue
		fi
		umask 0077
		LITE_NAS_CERTIFICATE_USER="$identity" create_signed_certificate "$identity" "$directory" client "$extension_file"
		chown "root:$certificate_user" "$directory/client.crt" "$directory/client.key"
		chmod 0640 "$directory/client.crt" "$directory/client.key"
		log.info "Issued $certificate_role NATS client certificate for $certificate_user"
	done
)

rotate_client_certificates() {
	local extension_file
	local certificate_user

	extension_file="$(mktemp)"

	cat >"$extension_file" <<'EOF'
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = clientAuth
subjectAltName = DNS:${ENV::LITE_NAS_CERTIFICATE_USER}
EOF

	for certificate_user in "${certificate_users[@]}"; do
		if [ "$rotate_only_if_missing" -eq 1 ] && [ -f "$litenas_transport_certificates_dir/$certificate_user/client.key" ] && client_certificate_matches_identity "$certificate_user"; then
			continue
		fi
		log.info "Rotating NATS client certificate: $certificate_user"
		LITE_NAS_CERTIFICATE_USER="$certificate_user" \
			create_signed_certificate "$certificate_user" "$litenas_transport_certificates_dir/$certificate_user" "client" "$extension_file"
	done
	rm -f "$extension_file"
}

normalize_certificate_permissions() {
	local nats_group="root"

	if getent group nats >/dev/null 2>&1; then
		nats_group="nats"
	fi

	chown -R "root:$nats_group" "$nats_certificate_dir"
	chmod 0750 "$nats_certificate_dir"
	find "$nats_certificate_dir" -type f -name '*.crt' -exec chmod 0640 {} +
	find "$nats_certificate_dir" -type f -name '*.key' -exec chmod 0640 {} +
	find "$nats_certificate_dir" -type f -name '*.srl' -exec chmod 0640 {} +

	chown "root:$litenas_group" "$litenas_config_dir" "$litenas_certificates_dir" "$litenas_transport_certificates_dir"
	chmod 0711 "$litenas_config_dir" "$litenas_certificates_dir" "$litenas_transport_certificates_dir"
	chown root:root "$litenas_transport_certificates_dir/root-ca.crt"
	chmod 0644 "$litenas_transport_certificates_dir/root-ca.crt"

	for certificate_user in "${certificate_users[@]}"; do
		chown -R "root:$certificate_user" "$litenas_transport_certificates_dir/$certificate_user"
		chmod 0750 "$litenas_transport_certificates_dir/$certificate_user"
		find "$litenas_transport_certificates_dir/$certificate_user" -type f -name '*.crt' -exec chmod 0640 {} +
		find "$litenas_transport_certificates_dir/$certificate_user" -type f -name '*.key' -exec chmod 0640 {} +
		find "$litenas_transport_certificates_dir/$certificate_user" -type f -name '*.csr' -exec chmod 0600 {} +
	done
	if [ -d "$litenas_transport_certificates_dir/lite-nas-backup-restore-cli" ]; then
		chown -R root:root "$litenas_transport_certificates_dir/lite-nas-backup-restore-cli"
		chmod 0755 "$litenas_transport_certificates_dir/lite-nas-backup-restore-cli"
		find "$litenas_transport_certificates_dir/lite-nas-backup-restore-cli" -type f -name '*.key' -exec chmod 0644 {} +
		find "$litenas_transport_certificates_dir/lite-nas-backup-restore-cli" -type f -name '*.crt' -exec chmod 0644 {} +
	fi

	if [ -d "$litenas_transport_certificates_dir/$cli_certificate_user" ]; then
		chown -R root:root "$litenas_transport_certificates_dir/$cli_certificate_user"
		chmod 0755 "$litenas_transport_certificates_dir/$cli_certificate_user"
		find "$litenas_transport_certificates_dir/$cli_certificate_user" -type f -name '*.crt' -exec chmod 0644 {} +
		find "$litenas_transport_certificates_dir/$cli_certificate_user" -type f -name '*.key' -exec chmod 0644 {} +
	fi
	if [ -d "$litenas_transport_certificates_dir/$network_cli_certificate_user" ]; then
		chown -R root:root "$litenas_transport_certificates_dir/$network_cli_certificate_user"
		chmod 0755 "$litenas_transport_certificates_dir/$network_cli_certificate_user"
		find "$litenas_transport_certificates_dir/$network_cli_certificate_user" -type f -name '*.crt' -exec chmod 0644 {} +
		find "$litenas_transport_certificates_dir/$network_cli_certificate_user" -type f -name '*.key' -exec chmod 0644 {} +
	fi
	if [ -d "$litenas_transport_certificates_dir/$zfs_cli_certificate_user" ]; then
		chown -R root:root "$litenas_transport_certificates_dir/$zfs_cli_certificate_user"
		chmod 0755 "$litenas_transport_certificates_dir/$zfs_cli_certificate_user"
		find "$litenas_transport_certificates_dir/$zfs_cli_certificate_user" -type f -name '*.crt' -exec chmod 0644 {} +
		find "$litenas_transport_certificates_dir/$zfs_cli_certificate_user" -type f -name '*.key' -exec chmod 0644 {} +
	fi
	if [ -d "$litenas_transport_certificates_dir/$system_logging_manager_cli_certificate_user" ]; then
		chown -R "root:$system_logging_manager_cli_access_group" "$litenas_transport_certificates_dir/$system_logging_manager_cli_certificate_user"
		chmod 0750 "$litenas_transport_certificates_dir/$system_logging_manager_cli_certificate_user"
		find "$litenas_transport_certificates_dir/$system_logging_manager_cli_certificate_user" -type f -name '*.crt' -exec chmod 0640 {} +
		find "$litenas_transport_certificates_dir/$system_logging_manager_cli_certificate_user" -type f -name '*.key' -exec chmod 0640 {} +
	fi
	if [ -d "$litenas_transport_certificates_dir/$security_logging_manager_cli_certificate_user" ]; then
		chown -R "root:$security_logging_manager_cli_access_group" "$litenas_transport_certificates_dir/$security_logging_manager_cli_certificate_user"
		chmod 0750 "$litenas_transport_certificates_dir/$security_logging_manager_cli_certificate_user"
		find "$litenas_transport_certificates_dir/$security_logging_manager_cli_certificate_user" -type f -name '*.crt' -exec chmod 0640 {} +
		find "$litenas_transport_certificates_dir/$security_logging_manager_cli_certificate_user" -type f -name '*.key' -exec chmod 0640 {} +
	fi
	if [ -d "$litenas_transport_certificates_dir/$security_automation_cli_certificate_user" ]; then
		chown -R "root:$security_automation_cli_access_group" "$litenas_transport_certificates_dir/$security_automation_cli_certificate_user"
		chmod 0750 "$litenas_transport_certificates_dir/$security_automation_cli_certificate_user"
		find "$litenas_transport_certificates_dir/$security_automation_cli_certificate_user" -type f -name '*.crt' -exec chmod 0640 {} +
		find "$litenas_transport_certificates_dir/$security_automation_cli_certificate_user" -type f -name '*.key' -exec chmod 0640 {} +
	fi
}

if [ -n "$certificate_role" ]; then
	rotate_role_client_certificates
	exit 0
fi

log.pushTask "Preparing LiteNAS certificate identity"
ensure_litenas_groups
ensure_directories
log.popTask

if [ "$rotate_only_if_missing" -eq 1 ] && required_certificates_are_current; then
	log.info "All expected NATS certificates already exist and match the current LiteNAS identity format; skipping rotation."
	exit 0
fi

log.pushTask "Rotating NATS certificates"
create_root_ca_if_missing
publish_client_ca_certificate
if [ "$rotate_only_if_missing" -eq 0 ] || [ ! -f "$nats_certificate_dir/server.key" ] || ! server_certificate_has_bridge_names; then
	rotate_server_certificate
fi
rotate_client_certificates
log.popTask

log.pushTask "Normalizing certificate permissions"
normalize_certificate_permissions
deploy.normalizeEtcPermissions /etc
log.popTask

if [ "$restart_services" -eq 1 ]; then
	deploy.restartAffectedServices
fi

log.info "NATS certificates rotated."
