#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_POSTFIX_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_POSTFIX_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

readonly LITE_NAS_POSTFIX_SERVICE_NAME="${LITE_NAS_POSTFIX_SERVICE_NAME:-postfix}"
readonly LITE_NAS_POSTFIX_CONFIG_SOURCE_DIR="${LITE_NAS_POSTFIX_CONFIG_SOURCE_DIR:-$LITE_NAS_REPO_ROOT/configs/etc/postfix}"
readonly LITE_NAS_POSTFIX_CONFIG_TARGET_DIR="${LITE_NAS_POSTFIX_CONFIG_TARGET_DIR:-/etc/postfix}"
readonly LITE_NAS_POSTFIX_MAIN_CF_SOURCE="${LITE_NAS_POSTFIX_MAIN_CF_SOURCE:-$LITE_NAS_POSTFIX_CONFIG_SOURCE_DIR/main.cf}"
readonly LITE_NAS_POSTFIX_MASTER_CF_SOURCE="${LITE_NAS_POSTFIX_MASTER_CF_SOURCE:-$LITE_NAS_POSTFIX_CONFIG_SOURCE_DIR/master.cf}"
readonly LITE_NAS_POSTFIX_MAIN_CF_TARGET="${LITE_NAS_POSTFIX_MAIN_CF_TARGET:-$LITE_NAS_POSTFIX_CONFIG_TARGET_DIR/main.cf}"
readonly LITE_NAS_POSTFIX_MASTER_CF_TARGET="${LITE_NAS_POSTFIX_MASTER_CF_TARGET:-$LITE_NAS_POSTFIX_CONFIG_TARGET_DIR/master.cf}"
readonly LITE_NAS_POSTFIX_AUTH_CONFIG_SOURCE="${LITE_NAS_POSTFIX_AUTH_CONFIG_SOURCE:-$LITE_NAS_POSTFIX_CONFIG_SOURCE_DIR/postfix.d/authentication.conf.example}"
readonly LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET_DIR="${LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET_DIR:-$LITE_NAS_POSTFIX_CONFIG_TARGET_DIR/postfix.d}"
readonly LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET="${LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET:-$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET_DIR/authentication.conf}"
readonly LITE_NAS_POSTFIX_SASL_PASSWD_TARGET="${LITE_NAS_POSTFIX_SASL_PASSWD_TARGET:-$LITE_NAS_POSTFIX_CONFIG_TARGET_DIR/sasl_passwd}"

deploy.postfix.requireTools() {
	local tool
	local tools=(install mkdir docker rm systemctl)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required Postfix/AppArmor tooling and retry."
	done
}

# Run Postfix maintenance commands against the host configuration and queue.
deploy.postfix.command() {
	local command="$1"
	shift
	docker run --rm --network none --userns host --user=0:0 \
		--cap-drop=ALL --cap-add=CHOWN --cap-add=DAC_OVERRIDE \
		--cap-add=FOWNER --cap-add=FSETID --cap-add=SETGID --cap-add=SETUID \
		--cap-add=KILL --cap-add=SYS_CHROOT --cap-add=SYS_RESOURCE \
		--security-opt=apparmor=lite-nas-postfix \
		--volume /etc/passwd:/etc/passwd:ro \
		--volume /etc/group:/etc/group:ro \
		--volume /etc/aliases:/etc/aliases:rw \
		--volume /etc/aliases.db:/etc/aliases.db:rw \
		--volume /etc/postfix:/etc/postfix:rw \
		--volume /var/spool/postfix:/var/spool/postfix:rw \
		--volume /var/lib/postfix:/var/lib/postfix:rw \
		--volume /var/log/lite-nas/postfix.log:/var/log/postfix.log:rw \
		--entrypoint "$command" "lite-nas/postfix:$(packageVersion.serviceImageTag)" "$@"
}

deploy.postfix.installConfig() {
	if [ ! -f "$LITE_NAS_POSTFIX_MAIN_CF_SOURCE" ]; then
		log.error "Missing Postfix main.cf source: $LITE_NAS_POSTFIX_MAIN_CF_SOURCE"
		exit 1
	fi
	if [ ! -f "$LITE_NAS_POSTFIX_MASTER_CF_SOURCE" ]; then
		log.error "Missing Postfix master.cf source: $LITE_NAS_POSTFIX_MASTER_CF_SOURCE"
		exit 1
	fi

	install -d -m 0755 "$LITE_NAS_POSTFIX_CONFIG_TARGET_DIR"
	install -d -m 0755 "$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET_DIR"
	if [ ! -f "$LITE_NAS_POSTFIX_MAIN_CF_TARGET" ]; then
		install -m 0644 "$LITE_NAS_POSTFIX_MAIN_CF_SOURCE" "$LITE_NAS_POSTFIX_MAIN_CF_TARGET"
	else
		log.info "Preserving existing Postfix main.cf."
	fi
	if [ ! -f "$LITE_NAS_POSTFIX_MASTER_CF_TARGET" ]; then
		install -m 0644 "$LITE_NAS_POSTFIX_MASTER_CF_SOURCE" "$LITE_NAS_POSTFIX_MASTER_CF_TARGET"
	else
		log.info "Preserving existing Postfix master.cf."
	fi

	if [ ! -f "$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET" ]; then
		if [ ! -f "$LITE_NAS_POSTFIX_AUTH_CONFIG_SOURCE" ]; then
			log.error "Missing Postfix authentication template: $LITE_NAS_POSTFIX_AUTH_CONFIG_SOURCE"
			exit 1
		fi

		install -m 0600 "$LITE_NAS_POSTFIX_AUTH_CONFIG_SOURCE" "$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET"
	fi
}

deploy.postfix.applyAuthenticationConfig() {
	local postfix_relay_host=""
	local postfix_relay_port=""
	local postfix_relay_username=""
	local postfix_relay_password=""
	local postfix_relay_tls_level="encrypt"
	local sasl_passwd_db=""

	if [ -f "$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET" ]; then
		# shellcheck disable=SC1090
		source "$LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET"
	fi

	sasl_passwd_db="${LITE_NAS_POSTFIX_SASL_PASSWD_TARGET}.db"

	if [ -z "$postfix_relay_host" ] && [ -z "$postfix_relay_port" ] && [ -z "$postfix_relay_username" ] && [ -z "$postfix_relay_password" ]; then
		log.info "Postfix relay authentication fields are empty; preserving existing relay settings."
		return 0
	fi

	if [ -z "$postfix_relay_host" ] || [ -z "$postfix_relay_port" ] || [ -z "$postfix_relay_username" ] || [ -z "$postfix_relay_password" ]; then
		log.error "Incomplete Postfix relay configuration in $LITE_NAS_POSTFIX_AUTH_CONFIG_TARGET"
		exit 1
	fi

	printf '[%s]:%s %s:%s\n' \
		"$postfix_relay_host" \
		"$postfix_relay_port" \
		"$postfix_relay_username" \
		"$postfix_relay_password" >"$LITE_NAS_POSTFIX_SASL_PASSWD_TARGET"
	chown root:root "$LITE_NAS_POSTFIX_SASL_PASSWD_TARGET"
	chmod 0600 "$LITE_NAS_POSTFIX_SASL_PASSWD_TARGET"
	deploy.postfix.command /usr/sbin/postmap "hash:$LITE_NAS_POSTFIX_SASL_PASSWD_TARGET"
	chown root:root "$sasl_passwd_db"
	chmod 0600 "$sasl_passwd_db"

	deploy.postfix.command /usr/sbin/postconf -e "relayhost = [${postfix_relay_host}]:${postfix_relay_port}"
	deploy.postfix.command /usr/sbin/postconf -e 'smtp_sasl_auth_enable = yes'
	deploy.postfix.command /usr/sbin/postconf -e "smtp_sasl_password_maps = hash:${LITE_NAS_POSTFIX_SASL_PASSWD_TARGET}"
	deploy.postfix.command /usr/sbin/postconf -e 'smtp_sasl_security_options = noanonymous'
	deploy.postfix.command /usr/sbin/postconf -e 'smtp_sasl_tls_security_options = noanonymous'
	deploy.postfix.command /usr/sbin/postconf -e "smtp_tls_security_level = ${postfix_relay_tls_level}"
}

deploy.postfix.validateConfig() {
	deploy.postfix.command /usr/sbin/postconf -e 'maillog_file = /var/log/postfix.log'
	deploy.postfix.command /usr/sbin/postconf -n >/dev/null
	deploy.postfix.command /usr/sbin/postconf inet_interfaces >/dev/null
	# Ubuntu package removal clears queue chroot support files without removing mail.
	deploy.postfix.command /usr/sbin/postfix check
}

deploy.postfix.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_POSTFIX_SERVICE_NAME.service"
}

deploy.postfix.deploy() {
	local should_start="${1:-1}"
	deploy.postfix.installConfig
	deploy.postfix.applyAuthenticationConfig
	deploy.postfix.validateConfig
	if [ "$should_start" = "1" ]; then
		deploy.postfix.enableAndStart
		return 0
	fi

	log.info "Skipping Postfix enable/start."
}
