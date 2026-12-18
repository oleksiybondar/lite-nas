#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

# The service name is supplied by a fixed entrypoint, never by a runtime request.
deploy.securityMonitor.requireTools() {
	local tool
	for tool in getent groupadd id useradd usermod install chmod chown realpath systemctl visudo rsyslogd setfacl python3; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.securityMonitor.ensureGroup() {
	if ! getent group "$1" >/dev/null 2>&1; then
		groupadd --system "$1"
	fi
}

deploy.securityMonitor.deployAntivirus() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local user=lite-nas-antivirus
	local image="${LITE_NAS_ANTIVIRUS_IMAGE:-lite-nas/antivirus:$(packageVersion.serviceImageTag)}"
	local image_archive="${LITE_NAS_ANTIVIRUS_IMAGE_ARCHIVE:-}"
	local config_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/antivirus.conf"
	local config_target=/etc/lite-nas/antivirus.conf
	local log_file=/var/log/lite-nas/antivirus.log
	local unit_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-antivirus.service"
	local updater_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-antivirus-updater.service"
	local updater_timer_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-antivirus-updater.timer"
	local legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.antivirus
	local legacy_sudoers=/etc/sudoers.d/lite-nas-antivirus
	local rsyslog_source="$LITE_NAS_REPO_ROOT/configs/etc/rsyslog.d/30-lite-nas-log-analysis.conf"
	local rsyslog_target=/etc/rsyslog.d/30-lite-nas-log-analysis.conf
	local rsyslog_apparmor_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis"
	local rsyslog_apparmor_target=/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis
	local antivirus_rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/antivirus.json"
	local antivirus_rule_target=/etc/lite-nas/log-analysis/rules.d/antivirus.json
	local old_profile_name=/usr/libexec/lite-nas/antivirus
	local unit

	deploy.securityMonitor.requireTools || return 1
	deploy.containerizedGoService.requireTools || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		image_archive=""
	elif [ ! -f "$source_binary" ] && [ -z "$image_archive" ]; then
		log.error "Missing antivirus binary or image archive."
		return 1
	fi
	if [ ! -f "$config_source" ] || [ ! -f "$unit_source" ] || [ ! -f "$updater_source" ] ||
		[ ! -f "$updater_timer_source" ] ||
		[ ! -f "$antivirus_rule_source" ]; then
		log.error "Missing antivirus configuration, unit, updater timer, or Log Analysis rule."
		return 1
	fi
	if ! getent passwd clamav >/dev/null || ! getent group clamav >/dev/null; then
		log.error "The host ClamAV package must provide its clamav account and mounted configuration."
		return 1
	fi

	if deploy.hasUsableSystemd; then
		for unit in lite-nas-antivirus.service lite-nas-antivirus-updater.service \
			lite-nas-antivirus-updater.timer; do
			if systemctl cat "$unit" >/dev/null 2>&1; then
				systemctl stop "$unit" || return 1
			fi
		done
		for unit in clamav-freshclam.service clamav-freshclam.timer; do
			if systemctl cat "$unit" >/dev/null 2>&1; then
				systemctl disable --now "$unit" || return 1
			fi
		done
	fi
	if [ -f "$legacy_profile" ]; then
		if [ -r /sys/kernel/security/apparmor/profiles ] &&
			grep -Fq "$old_profile_name " /sys/kernel/security/apparmor/profiles; then
			apparmor_parser -R "$legacy_profile" || return 1
		fi
		rm -f -- "$legacy_profile" || return 1
	fi
	if [ -L "$legacy_sudoers" ] || { [ -e "$legacy_sudoers" ] && [ ! -f "$legacy_sudoers" ]; }; then
		log.error "Refusing to remove a non-regular legacy antivirus sudoers file."
		return 1
	fi
	rm -f -- "$legacy_sudoers" || return 1

	deploy.securityMonitor.ensureGroup lite-nas
	deploy.securityMonitor.ensureGroup "$user"
	deploy.securityMonitor.ensureGroup lite-nas-operator
	deploy.securityMonitor.ensureGroup lite-nas-security
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$user" --groups "lite-nas,lite-nas-operator,lite-nas-security" "$user" || return 1
	else
		usermod --gid "$user" --append --groups "lite-nas,lite-nas-operator,lite-nas-security" "$user" || return 1
	fi

	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	install -d -m 0711 -o root -g lite-nas /etc/lite-nas || return 1
	deploy.installMergedConfig "$config_source" "$config_target" "$user" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue "$config_target" messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$config_target" scan host_prefix \
		/mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$config_target" logging file_path \
		/var/log/antivirus.log /var/log/lite-nas/antivirus.log || return 1
	deploy.containerizedGoService.prepareLogTarget "$user" "$user" /var/log/lite-nas "$log_file" || return 1
	deploy.containerizedGoService.installEnvironment \
		"$user" "$user" /etc/lite-nas/antivirus.env ANTIVIRUS "$image" \
		lite-nas lite-nas-operator lite-nas-security || return 1
	deploy.containerizedGoService.installEnvironment \
		clamav clamav /etc/lite-nas/antivirus-updater.env ANTIVIRUS_UPDATER "$image" || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/antivirus/Dockerfile" antivirus "$image_archive" || return 1
	deploy.containerizedGoService.installProfile usr.libexec.lite-nas.antivirus-container || return 1
	deploy.containerizedGoService.installProfile usr.libexec.lite-nas.antivirus-updater || return 1
	deploy.containerizedGoService.removeHostBinary /usr/libexec/lite-nas/antivirus || return 1

	deploy.containerizedGoService.installResourceSlice antivirus /etc/systemd/system || return 1
	install -D -m 0644 "$unit_source" /etc/systemd/system/lite-nas-antivirus.service || return 1
	install -D -m 0644 "$updater_source" /etc/systemd/system/lite-nas-antivirus-updater.service || return 1
	install -D -m 0644 "$updater_timer_source" /etc/systemd/system/lite-nas-antivirus-updater.timer || return 1
	install -D -m 0644 "$rsyslog_source" "$rsyslog_target" || return 1
	install -D -m 0644 "$rsyslog_apparmor_source" "$rsyslog_apparmor_target" || return 1
	if getent passwd lite-nas-log-analysis >/dev/null; then
		install -d -m 0750 -o lite-nas-log-analysis -g lite-nas /etc/lite-nas/log-analysis/rules.d || return 1
		if [ -L "$antivirus_rule_target" ] ||
			{ [ -e "$antivirus_rule_target" ] && [ ! -f "$antivirus_rule_target" ]; }; then
			log.error "Expected a regular antivirus Log Analysis rule file."
			return 1
		fi
		if [ ! -e "$antivirus_rule_target" ]; then
			install -m 0640 -o lite-nas-log-analysis -g lite-nas \
				"$antivirus_rule_source" "$antivirus_rule_target" || return 1
		else
			chown lite-nas-log-analysis:lite-nas "$antivirus_rule_target" || return 1
			chmod 0640 "$antivirus_rule_target" || return 1
		fi
	fi

	if [ "$should_start" = "1" ]; then
		if deploy.hasUsableSystemd; then
			if systemctl cat lite-nas-log-analysis.service >/dev/null 2>&1; then
				systemctl try-restart lite-nas-log-analysis.service || return 1
			fi
			deploy.securityMonitor.activateRsyslogForwarding || return 1
		fi
		deploy.enableAndRefreshService lite-nas-antivirus.service || return 1
		deploy.enableAndRefreshService lite-nas-antivirus-updater.timer || return 1
		return 0
	fi

	log.info "Skipping antivirus enable/start."
}

deploy.securityMonitor.deployNetworkSecurity() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_NETWORK_SECURITY_IMAGE_ARCHIVE:-}}"
	local user=lite-nas-network-security
	local image="${LITE_NAS_NETWORK_SECURITY_IMAGE:-lite-nas/network-security:$(packageVersion.serviceImageTag)}"
	local config_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/network-security.conf"
	local config_target=/etc/lite-nas/network-security.conf
	local unit_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-network-security.service"
	local rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/network-security.json"
	local profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/lite-nas-network-security"
	local log_file=/var/log/lite-nas/network-security.log

	deploy.securityMonitor.requireTools || return 1
	deploy.containerizedGoService.requireTools || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		[ ! -f "$source_binary" ] && [ -z "$image_archive" ]; then
		log.error "Missing network-security binary or image archive."
		return 1
	fi
	if [ ! -f "$config_source" ] || [ ! -f "$unit_source" ] ||
		[ ! -f "$rule_source" ] || [ ! -f "$profile_source" ]; then
		log.error "Missing Network Security configuration, unit, profile, or Log Analysis rule."
		return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat lite-nas-network-security.service >/dev/null 2>&1; then
		systemctl stop lite-nas-network-security.service || return 1
	fi

	deploy.securityMonitor.ensureGroup lite-nas
	deploy.securityMonitor.ensureGroup "$user"
	deploy.securityMonitor.ensureGroup lite-nas-security
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent \
			--shell /usr/sbin/nologin --gid "$user" \
			--groups "lite-nas,lite-nas-security" "$user" || return 1
	else
		usermod --gid "$user" --append --groups "lite-nas,lite-nas-security" "$user" || return 1
	fi

	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	install -d -m 0711 -o root -g lite-nas /etc/lite-nas || return 1
	deploy.installMergedConfig "$config_source" "$config_target" "$user" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue "$config_target" messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$config_target" logging file_path \
		/var/log/network-security.log /var/log/lite-nas/network-security.log || return 1
	deploy.containerizedGoService.prepareLogTarget \
		"$user" "$user" /var/log/lite-nas "$log_file" || return 1
	deploy.containerizedGoService.installEnvironment \
		"$user" "$user" /etc/lite-nas/network-security.env NETWORK_SECURITY "$image" lite-nas || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/network-security/Dockerfile" network-security "$image_archive" || return 1
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.network-security \
		/usr/libexec/lite-nas/network-security || return 1
	deploy.containerizedGoService.installProfile lite-nas-network-security || return 1
	deploy.containerizedGoService.removeHostBinary /usr/libexec/lite-nas/network-security || return 1
	deploy.containerizedGoService.installResourceSlice network-security /etc/systemd/system || return 1
	install -D -m 0644 "$unit_source" /etc/systemd/system/lite-nas-network-security.service || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService lite-nas-network-security.service || return 1
		return 0
	fi
	log.info "Skipping network-security enable/start."
}

deploy.securityMonitor.deploy() {
	local name="$1"
	local source_binary="$2"
	local should_start="${3:-1}"
	local user="lite-nas-$name"
	if [ "$name" = "operational-safety-automation" ]; then
		user="lite-nas-ops-automation"
	fi
	local extra_groups="lite-nas,$user"
	local target="/usr/libexec/lite-nas/$name"
	local config_target="/etc/lite-nas/$name.conf"
	local log_target="/var/log/lite-nas/$name.log"
	local config_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/$name.conf"
	local unit_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-$name.service"
	local rules_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d"
	local rules_target=/etc/lite-nas/log-analysis/rules.d
	local image_archive="${LITE_NAS_LOG_ANALYSIS_IMAGE_ARCHIVE:-}"
	local image
	image="lite-nas/$name:$(packageVersion.serviceImageTag)" || return 1
	local log_dir=/var/log/lite-nas

	if [ "$name" = "antivirus" ]; then
		deploy.securityMonitor.deployAntivirus "$source_binary" "$should_start"
		return $?
	fi
	if [ "$name" = "network-security" ]; then
		deploy.securityMonitor.deployNetworkSecurity \
			"$source_binary" "$should_start" "${4:-${LITE_NAS_NETWORK_SECURITY_IMAGE_ARCHIVE:-}}"
		return $?
	fi

	case "$name" in
	log-analysis | network-security | security-automation | operational-safety-automation) ;;
	*)
		log.error "Unknown security monitor: $name"
		return 2
		;;
	esac
	if [ "$name" = "log-analysis" ]; then
		deploy.containerizedGoService.requireTools || return 1
		log_dir=/var/log/lite-nas
		log_target="$log_dir/log-analysis.log"
	fi
	if [ ! -f "$config_source" ] || [ ! -f "$unit_source" ] ||
		{ [ "$name" != "log-analysis" ] && [ ! -f "$source_binary" ]; } ||
		{ [ "$name" = "log-analysis" ] && [ ! -f "$source_binary" ] && [ -z "$image_archive" ] && [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; }; then
		log.error "Missing binary, configuration, or unit for $name"
		return 1
	fi
	if [ "$name" != "log-analysis" ]; then
		image_archive="${4:-}"
		deploy.containerizedGoService.requireTools || return 1
		deploy.containerizedGoService.installImage "$source_binary" "$image" \
			"$LITE_NAS_REPO_ROOT/docker/$name/Dockerfile" "$name" "$image_archive" || return 1
		if deploy.hasUsableSystemd && systemctl cat "lite-nas-$name.service" >/dev/null 2>&1; then
			systemctl stop "lite-nas-$name.service" || return 1
		fi
	fi
	deploy.securityMonitor.ensureGroup lite-nas
	deploy.securityMonitor.ensureGroup "$user"
	case "$name" in
	log-analysis | network-security | security-automation | operational-safety-automation)
		deploy.securityMonitor.ensureGroup lite-nas-security
		extra_groups="$extra_groups,lite-nas-security"
		;;
	esac
	if [ "$name" = "operational-safety-automation" ]; then
		deploy.securityMonitor.ensureGroup lite-nas-operator
		extra_groups="$extra_groups,lite-nas-operator"
	fi
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" --groups "$extra_groups" "$user"
	else
		usermod --gid "$user" --append --groups "$extra_groups" "$user"
	fi

	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user"
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing
	if [ "$name" = "log-analysis" ]; then
		setfacl -m "u:$user:r" /etc/lite-nas/certificates/identities/root-ca.crt || return 1
	fi
	install -d -m 0755 /usr/libexec/lite-nas
	if [ "$name" = "log-analysis" ]; then
		deploy.containerizedGoService.installImage "$source_binary" "$image" \
			"$LITE_NAS_REPO_ROOT/docker/log-analysis/Dockerfile" log-analysis "$image_archive" || return 1
		deploy.containerizedGoService.installProfile usr.libexec.lite-nas.log-analysis || return 1
	else
		if [ "$(realpath "$source_binary")" = "$(realpath -m "$target")" ]; then
			chmod 0755 "$target"
		else
			install -m 0755 "$source_binary" "$target"
		fi
	fi
	install -d -m 0711 -o root -g lite-nas /etc/lite-nas
	deploy.installMergedConfig "$config_source" "$config_target" "$user" lite-nas || return 1
	case "$name" in
	log-analysis | security-automation)
		deploy.containerizedGoService.setConfigValue "$config_target" messaging url \
			tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
		;;
	esac
	if [ "$name" = "log-analysis" ]; then
		deploy.containerizedGoService.setConfigValue "$config_target" logging file_path \
			/var/log/log-analysis.log /var/log/lite-nas/log-analysis.log || return 1
	fi
	# The old packaged value must follow the migrated drop-ins. Other host
	# paths remain administrator-owned settings.
	if [ "$name" = "log-analysis" ] || [ "$name" = "security-automation" ] || [ "$name" = "operational-safety-automation" ]; then
		sed -i "s@^rules_file=/etc/lite-nas/$name/rules.json\$@rules_file=/etc/lite-nas/$name/rules.d@" "$config_target"
	fi
	if [ "$name" = "operational-safety-automation" ]; then
		deploy.containerizedGoService.setConfigValue "$config_target" messaging url \
			tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
		# Earlier installs used the service name for transport cert paths, while
		# the NATS account and certificate belong to lite-nas-ops-automation.
		sed -i \
			-e 's@/transport/lite-nas-operational-safety-automation/client.crt@/transport/lite-nas-ops-automation/client.crt@' \
			-e 's@/transport/lite-nas-operational-safety-automation/client.key@/transport/lite-nas-ops-automation/client.key@' \
			"$config_target"
	fi
	if [ "$name" = "log-analysis" ]; then
		if [ "$LITE_NAS_REPO_ROOT" != /usr/libexec/lite-nas ]; then
			install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/deploy/log-analysis-network.sh" \
				/usr/libexec/lite-nas/scripts/deploy/log-analysis-network.sh || return 1
		fi
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-log-analysis-network.service" \
			/etc/systemd/system/lite-nas-log-analysis-network.service || return 1
		install -d -m 0750 -o "$user" -g lite-nas /etc/lite-nas/log-analysis
		local legacy_rules=/etc/lite-nas/log-analysis/rules.json
		if [ -f "$legacy_rules" ] && [ ! -d "$rules_target" ]; then
			deploy.securityMonitor.retireLegacyLogAnalysisRules "$legacy_rules"
			if [ -f "$legacy_rules" ]; then
				python3 "$DEPLOY_HELPER_DIR/merge-security-action-rules.py" log-analysis "$legacy_rules" "$rules_source"
			fi
		fi
		deploy.securityMonitor.installRuleDropins "$legacy_rules" "$rules_source" "$rules_target" "$user"
		install -D -m 0644 -o root -g root "$LITE_NAS_REPO_ROOT/configs/etc/rsyslog.d/30-lite-nas-log-analysis.conf" \
			/etc/rsyslog.d/30-lite-nas-log-analysis.conf
		install -D -m 0644 -o root -g root "$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis" \
			/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis
		if getent passwd syslog >/dev/null; then
			for access_log in \
				/var/log/lite-nas/file-service.log \
				/var/log/lite-nas/stream-service.log \
				/var/log/lite-nas/auth-service.log \
				/var/log/lite-nas/docker-manager.log \
				/var/log/lite-nas/antivirus.log \
				/var/log/lite-nas/moments.log \
				/var/log/lite-nas/moments-media-processor.log \
				/var/log/lite-nas/moments-captions.log \
				/var/log/lite-nas/moments-vectors.log \
				/var/log/lite-nas/moments-translate.log \
				/var/log/lite-nas/zfs-manager.log \
				/var/log/lite-nas/users-manager.log; do
				if [ -f "$access_log" ]; then
					setfacl -m u:syslog:r "$access_log" || return 1
				fi
			done
		fi
	fi
	if [ "$name" = "security-automation" ]; then
		chown root:root "$target"
		chmod 0755 "$target"
		local automation_rules_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/security-automation/rules.d"
		local automation_rules_target=/etc/lite-nas/security-automation/rules.d
		install -d -m 0750 -o root -g lite-nas /etc/lite-nas/security-automation
		local legacy_automation_rules=/etc/lite-nas/security-automation/rules.json
		if [ -f "$legacy_automation_rules" ] && [ ! -d "$automation_rules_target" ]; then
			python3 "$DEPLOY_HELPER_DIR/merge-security-action-rules.py" security-automation "$legacy_automation_rules" "$automation_rules_source"
		fi
		deploy.securityMonitor.installRuleDropins "$legacy_automation_rules" "$automation_rules_source" "$automation_rules_target" root
		local analysis_rules_target=/etc/lite-nas/log-analysis/rules.d
		local legacy_analysis_rules=/etc/lite-nas/log-analysis/rules.json
		local analysis_rules_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d"
		if [ -f "$legacy_analysis_rules" ] && [ ! -d "$analysis_rules_target" ]; then
			python3 "$DEPLOY_HELPER_DIR/merge-security-action-rules.py" log-analysis "$legacy_analysis_rules" "$analysis_rules_source"
			deploy.securityMonitor.installRuleDropins "$legacy_analysis_rules" "$analysis_rules_source" "$analysis_rules_target" lite-nas-log-analysis
			if [ "$should_start" = "1" ] && deploy.hasUsableSystemd; then
				systemctl try-restart lite-nas-log-analysis.service
			fi
		fi
		install -d -m 0700 -o "$user" -g "$user" /var/lib/lite-nas/security-automation
		deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-security-automation || return 1
	fi
	if [ "$name" = "operational-safety-automation" ]; then
		chown root:root "$target"
		chmod 0755 "$target"
		local safety_rules_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/operational-safety-automation/rules.d"
		local safety_rules_target=/etc/lite-nas/operational-safety-automation/rules.d
		install -d -m 0750 -o root -g lite-nas /etc/lite-nas/operational-safety-automation
		deploy.securityMonitor.installRuleDropins /etc/lite-nas/operational-safety-automation/rules.json "$safety_rules_source" "$safety_rules_target" root
		local event_id_directory=/var/lib/lite-nas/operational-safety-automation/event-ids
		if [ -L "${event_id_directory%/*}" ] || [ -L "$event_id_directory" ] ||
			{ [ -e "$event_id_directory" ] && [ ! -d "$event_id_directory" ]; }; then
			log.error "Expected a real Operational Safety event ID directory."
			return 1
		fi
		install -d -m 0700 -o "$user" -g "$user" "$event_id_directory" || return 1
		# The former root service wrote the counters as mode 0600.
		find "$event_id_directory" -maxdepth 1 -type f -links 1 \
			-exec chown --no-dereference -- "$user:$user" {} + || return 1
	fi
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas
	if [ "$name" = "log-analysis" ]; then
		deploy.containerizedGoService.prepareLogTarget "$user" "$user" "$log_dir" "$log_target" \
			/var/log/container-logs/lite-nas-log-analysis/log-analysis.log || return 1
		deploy.containerizedGoService.installEnvironment \
			"$user" "$user" /etc/lite-nas/log-analysis.env LOG_ANALYSIS "$image" \
			lite-nas || return 1
	else
		local prefix="${name^^}" effect="lite-nas-$name-effect"
		prefix="${prefix//-/_}"
		deploy.containerizedGoService.setConfigValue "$config_target" logging file_path \
			"/var/log/$name.log" "/var/log/lite-nas/$name.log" || return 1
		deploy.containerizedGoService.prepareLogTarget "$user" "$user" "$log_dir" "$log_target" || return 1
		deploy.containerizedGoService.installEnvironment \
			"$user" "$user" "/etc/lite-nas/$name.env" "$prefix" "$image" lite-nas || return 1
		if [ "$name" = "operational-safety-automation" ]; then
			deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-operational-safety-automation || return 1
			deploy.containerizedGoService.removeLegacyProfile \
				/etc/apparmor.d/usr.libexec.lite-nas.operational-safety-automation "$target" || return 1
		fi
		deploy.containerizedGoService.installProfile "lite-nas-$name" || return 1
		deploy.containerizedGoService.installProfile "$effect" || return 1
		local suffix
		for suffix in .socket @.service; do
			install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$effect$suffix" \
				"/etc/systemd/system/$effect$suffix" || return 1
		done
		deploy.containerizedGoService.installLogAnalysisDropIn "$rules_source/$name.json" || return 1
		deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/backup.d/$name.conf" \
			"/etc/lite-nas/backup.d/$name.conf" root root || return 1
	fi
	case "$name" in
	log-analysis | security-automation | operational-safety-automation)
		deploy.containerizedGoService.installResourceSlice "$name" /etc/systemd/system || return 1
		;;
	esac
	install -D -m 0644 "$unit_source" "/etc/systemd/system/lite-nas-$name.service"
	if [ "$name" = "log-analysis" ]; then
		deploy.containerizedGoService.removeHostBinary "$target" || return 1
	fi
	if [ "$name" = "log-analysis" ] && [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		if deploy.hasUsableSystemd; then
			if systemctl is-active --quiet lite-nas-log-analysis.socket; then
				systemctl stop lite-nas-log-analysis.socket || return 1
			fi
			if systemctl is-enabled --quiet lite-nas-log-analysis.socket; then
				systemctl disable lite-nas-log-analysis.socket || return 1
			fi
		fi
		rm -f /etc/systemd/system/lite-nas-log-analysis.socket || return 1
		if deploy.hasUsableSystemd; then
			systemctl daemon-reload || return 1
		fi
	fi
	if [ "$should_start" = "1" ]; then
		if [ "$name" = "log-analysis" ]; then
			deploy.securityMonitor.refreshLogAnalysis
		else
			deploy.enableAndRefreshService "lite-nas-$name.service" || return 1
			deploy.containerizedGoService.activateLogAnalysisForwarding
		fi
	fi
}

# Keep administrator edits and add only newly packaged subsystem files.
deploy.securityMonitor.installRuleDropins() {
	local legacy="$1" source="$2" target="$3" owner="$4" file
	python3 "$DEPLOY_HELPER_DIR/migrate-rule-dropins.py" "$legacy" "$source" "$target"
	install -d -m 0750 -o "$owner" -g lite-nas "$target"
	for file in "$source"/*.json; do
		if [ ! -e "$target/$(basename "$file")" ]; then
			install -m 0640 -o "$owner" -g lite-nas "$file" "$target/$(basename "$file")"
		fi
	done
	for file in "$target"/*.json; do
		chown "$owner:lite-nas" "$file"
		chmod 0640 "$file"
	done
	python3 "$DEPLOY_HELPER_DIR/migrate-rule-dropins.py" --repair-rule-drift "$source" "$target"
}

# Log Analysis binds its private TCP listener in the container. Start it before
# reloading rsyslog; its disk-assisted action queue holds records while the
# container restarts.
deploy.securityMonitor.refreshLogAnalysis() {
	if ! deploy.hasUsableSystemd; then
		log.warn "No usable systemd is available for lite-nas-log-analysis; skipping enable/start."
		return 0
	fi
	systemctl daemon-reload || return 1
	systemctl enable lite-nas-log-analysis.service || return 1
	systemctl restart lite-nas-log-analysis.service || return 1
	deploy.securityMonitor.activateRsyslogForwarding || return 1
}

# rsyslog loads /etc/rsyslog.d only at startup, so the forwarding action is
# active only after a restart. The full configuration is validated first,
# because a broken drop-in would stop host logging. The distribution rsyslogd
# AppArmor profile is reloaded only when it is already loaded, so the
# lite-nas-log-analysis include applies without enforcing a disabled profile.
deploy.securityMonitor.activateRsyslogForwarding() {
	local profiles=/sys/kernel/security/apparmor/profiles
	local rsyslog_profile=/etc/apparmor.d/usr.sbin.rsyslogd

	rsyslogd -N1 >/dev/null
	if [ -r "$profiles" ] && [ -f "$rsyslog_profile" ] && grep -q '^rsyslogd ' "$profiles"; then
		apparmor_parser -r -T -W "$rsyslog_profile"
	fi
	systemctl restart rsyslog.service
}

# Rules written for the removed file-tailing source (`path` with the
# `rsyslog_auth` format) cannot be loaded by the socket ingress. Keep the old
# file for manual review and let deployment install the packaged default.
deploy.securityMonitor.retireLegacyLogAnalysisRules() {
	local rules_target="$1"
	local backup="$rules_target.pre-rsyslog-socket"

	if [ ! -f "$rules_target" ] || ! grep -q '"rsyslog_auth"' "$rules_target"; then
		return 0
	fi
	log.warn "Replacing legacy Log Analysis rules; the previous file is kept at $backup"
	mv -f "$rules_target" "$backup"
}
