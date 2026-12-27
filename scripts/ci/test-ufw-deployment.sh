#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../deploy/ufw.sh"

ufw_call_log="$(mktemp)"
trap 'rm -f -- "$ufw_call_log"' EXIT
ufw() {
	printf "%s\n" "$*" >>"$ufw_call_log"
	if [[ "$*" == "status numbered" ]]; then
		cat <<'RULES'
[ 1] 8080/tcp                   ALLOW IN    Anywhere
[ 2] 80/tcp                     ALLOW IN    192.0.2.10
[ 3] 25/tcp on br-ln-smtp       ALLOW IN    172.30.79.2 # LiteNAS system SMTP
[ 4] Anywhere on docker0        ALLOW IN    Anywhere
RULES
	fi
}

deploy.ufw.applyPolicy
calls="$(cat "$ufw_call_log")"
if grep -qE '(^| )delete( |$)' <<<"$calls"; then
	printf 'UFW reconciliation tried to delete an existing rule.\n' >&2
	exit 1
fi
for rule in 'default deny incoming' 'default deny routed' 'deny 80/tcp' 'deny 25/tcp' 'deny 465/tcp' 'deny 587/tcp' 'reload'; do
	grep -Fxq -- "$rule" <<<"$calls"
done
