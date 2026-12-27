#!/usr/bin/env bash

# Resolve the fixed SHARE_ROOT entry without interpreting the rest of the environment file.
deploy.sharing.savedRoot() {
	local protocol="$1"
	local environment="/etc/lite-nas/$protocol-manager.env"
	if [ -r "$environment" ]; then
		sed -n 's/^SHARE_ROOT=//p' "$environment"
	fi
}

# Check that a fresh local setup can be seeded without modifying existing daemon configurations.
deploy.sharing.checkInitialization() {
	local name destination legacy_config
	if ! getent ahostsv6 ::1 >/dev/null; then
		log.error "Fresh sharing uses Ganesha on IPv6 loopback. Enable IPv6 or provide a Ganesha configuration and both share roots."
		return 1
	fi
	for legacy_config in /etc/exports /etc/exports.d/*.exports; do
		if [ -f "$legacy_config" ] && grep -Eq '^[[:space:]]*[^#[:space:]]' "$legacy_config"; then
			log.error "Existing NFS exports at $legacy_config. Specify the approved roots and migrate them before starting Ganesha."
			return 1
		fi
	done
	for name in smb ganesha; do
		if [ "$name" = smb ]; then destination=/etc/samba/smb.conf; else destination=/etc/ganesha/ganesha.conf; fi
		if [ "$name" = smb ] && [ -f "$destination" ] && [ ! -L "$destination" ] &&
			sed 's/map to guest = Bad User/map to guest = Never/' "$LITE_NAS_REPO_ROOT/configs/sharing/smb.conf" | cmp -s -- "$destination" -; then
			continue
		fi
		if [ -L "$destination" ] || { [ -e "$destination" ] && ! cmp -s -- "$LITE_NAS_REPO_ROOT/configs/sharing/$name.conf" "$destination"; }; then
			log.error "Existing daemon configuration at $destination. Use the existing-share deployment path."
			return 1
		fi
	done
}

# Seed only missing loopback configurations and create the two empty data roots.
deploy.sharing.initialize() {
	local name destination
	deploy.sharing.checkInitialization || return 1
	install -d -o root -g root -m 0755 /srv/lite-nas/shares/samba /srv/lite-nas/shares/nfs || return 1
	for name in smb ganesha; do
		if [ "$name" = smb ]; then destination=/etc/samba/smb.conf; else destination=/etc/ganesha/ganesha.conf; fi
		if [ ! -e "$destination" ]; then
			install -D -o root -g root -m 0644 "$LITE_NAS_REPO_ROOT/configs/sharing/$name.conf" "$destination" || return 1
		fi
	done
}

# Give the Samba service identity ownership only of newly initialized database directories.
deploy.sharing.prepareSambaState() {
	local directory
	for directory in /var/lib/samba /var/lib/samba/private /var/lib/samba/cache /var/lib/samba/lock; do
		if [ ! -e "$directory" ]; then
			install -d -m 0700 -o lite-nas-samba-manager -g lite-nas-samba-manager "$directory" || return 1
		fi
	done
}

# Upgrade the original empty template without rewriting an operator-managed smb.conf.
deploy.sharing.configureSambaGuests() {
	local config=/etc/samba/smb.conf
	local template="$LITE_NAS_REPO_ROOT/configs/sharing/smb.conf"
	if [ -f "$config" ] && [ ! -L "$config" ] &&
		sed 's/map to guest = Bad User/map to guest = Never/' "$template" | cmp -s -- "$config" -; then
		install -o root -g root -m 0644 "$template" "$config"
	fi
}

# Grant the manager access to existing standalone Samba state during migration.
deploy.sharing.repairSambaEnrollment() {
	local image="$1" file directory role
	local account=lite-nas-samba-manager
	local databases=(
		/var/lib/samba/private/secrets.tdb
		/var/lib/samba/private/passdb.tdb
		/var/lib/samba/account_policy.tdb
		/var/lib/samba/group_mapping.tdb
		/var/lib/samba/registry.tdb
	)
	if [ ! -f /etc/samba/smb.conf ] || [ ! -d /var/lib/samba ]; then
		return 0
	fi
	if [ -L /var/lib/samba ] || [ -L /var/lib/samba/private ]; then
		log.error "Expected local Samba state directories under /var/lib/samba."
		return 1
	fi
	for file in "${databases[@]}"; do
		if [ -L "$file" ] || { [ -e "$file" ] && [ ! -f "$file" ]; }; then
			log.error "Expected a regular standalone Samba database: $file"
			return 1
		fi
	done
	# The role check reads global settings. Skip loading registry-backed shares
	# so testparm can run without opening or creating a persistent database.
	role="$(docker run --rm --network none --read-only --cap-drop=ALL \
		--mount type=bind,src=/etc/samba,dst=/etc/samba,readonly \
		--entrypoint /usr/bin/testparm "$image" --suppress-prompt \
		'--option=registry shares=no' '--option=lock directory=/run' \
		'--option=cache directory=/run' '--option=pid directory=/run' \
		'--parameter-name=server role' /etc/samba/smb.conf)" || return 1
	if [ "$role" != "standalone server" ]; then
		log.error "Samba enrollment requires a standalone server. Existing domain secrets were left untouched."
		return 1
	fi
	for directory in /var/lib/samba /var/lib/samba/private; do
		if [ -d "$directory" ] && ! runuser -u "$account" -g "$account" -- test -x "$directory"; then
			setfacl -m "u:$account:--x" -- "$directory" || return 1
		fi
	done
	for file in "${databases[@]}"; do
		if [ -f "$file" ]; then
			setfacl -m "u:$account:rw" -- "$file" || return 1
		fi
	done
}

# Extend the previous packaged permission lines in the staged config only.
deploy.sharing.addSambaPasswordAuthorization() {
	local file="$1"
	local subscribe='        subscribe: ["_INBOX.>", "samba-manager.rpc.list", "samba-manager.rpc.share.create", "samba-manager.rpc.user.enroll"]'
	local publish='          "samba-manager.rpc.user.enroll",'
	if [ "$(grep -Fc '"samba-manager.rpc.user.password"' "$file" || true)" -ne 0 ] ||
		[ "$(grep -Fxc "$subscribe" "$file" || true)" -ne 1 ] ||
		[ "$(grep -Fxc "$publish" "$file" || true)" -ne 1 ]; then
		return 0
	fi
	awk -v subscribe="$subscribe" -v publish="$publish" '
		$0 == subscribe { sub(/]$/, ", \"samba-manager.rpc.user.password\"]") }
		{ print }
		$0 == publish { print "          \"samba-manager.rpc.user.password\"," }
	' "$file" >"$file.next"
	cat "$file.next" >"$file"
	rm -- "$file.next"
}
