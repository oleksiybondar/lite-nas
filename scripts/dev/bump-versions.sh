#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../config/version.conf"

readonly LITE_NAS_VERSION_CONFIG="$LITE_NAS_REPO_ROOT/scripts/config/version.conf"
readonly LITE_NAS_DEB_PACKAGE_CHANGELOGS=(
	"$LITE_NAS_REPO_ROOT/packaging/debian/lite-nas/usr/share/doc/lite-nas/changelog.Debian"
)

usage() {
	cat <<'MSG'
Usage: scripts/dev/bump-versions.sh

Interactive developer helper that updates:
- the repository base Debian package version config
- Debian changelog headers for known packages
- lite-nas/shared dependency versions in known service/app go.mod files
MSG
}

replace_in_file() {
	local path="$1"
	local before="$2"
	local after="$3"

	if ! grep -Fq "$before" "$path"; then
		log.error "Expected text not found in $path: $before"
		exit 1
	fi

	python3 - "$path" "$before" "$after" <<'PY'
from pathlib import Path
import sys

path = Path(sys.argv[1])
before = sys.argv[2]
after = sys.argv[3]

content = path.read_text(encoding="utf-8")
updated = content.replace(before, after)

if content == updated:
    raise SystemExit(f"replacement target not updated in {path}")

path.write_text(updated, encoding="utf-8")
PY
}

prompt_new_version() {
	local label="$1"
	local current="$2"
	local response=""

	printf '%s current %s\n' "$label:" "$current" >&2
	printf 'new version: ' >&2
	IFS= read -r response

	if [ -z "$response" ]; then
		printf '%s\n' "$current"
		return
	fi

	printf '%s\n' "$response"
}

normalize_go_module_version() {
	local version="$1"

	if [[ "$version" == v* ]]; then
		printf '%s\n' "$version"
		return
	fi

	printf 'v%s\n' "$version"
}

current_deb_version() {
	printf '%s\n' "$LITE_NAS_BASE_VERSION"
}

current_shared_version() {
	local first_consumer=""
	local consumers=()
	mapfile -t consumers < <(shared_consumer_go_mods)
	first_consumer="${consumers[0]:-}"

	if [ -z "$first_consumer" ]; then
		return
	fi

	python3 - "$first_consumer" <<'PY'
from pathlib import Path
import re
import sys

content = Path(sys.argv[1]).read_text(encoding="utf-8")
match = re.search(r'^\s*(?:require\s+)?lite-nas/shared\s+(v[^\s]+)\s*$', content, re.MULTILINE)
if match:
    print(match.group(1))
PY
}

shared_consumer_go_mods() {
	find "$LITE_NAS_REPO_ROOT/services" "$LITE_NAS_REPO_ROOT/apps" -name go.mod -print |
		sort |
		while IFS= read -r go_mod; do
			if grep -Eq '(^require lite-nas/shared [^ ]+$)|(^[[:space:]]+lite-nas/shared [^ ]+$)' "$go_mod"; then
				printf '%s\n' "$go_mod"
			fi
		done
}

replace_shared_version_in_file() {
	local path="$1"
	local new_version="$2"

	python3 - "$path" "$new_version" <<'PY'
from pathlib import Path
import re
import sys

path = Path(sys.argv[1])
new_version = sys.argv[2]
content = path.read_text(encoding="utf-8")
updated, count = re.subn(
    r'(^\s*(?:require\s+)?lite-nas/shared\s+)(v[^\s]+)(\s*$)',
    rf'\g<1>{new_version}\g<3>',
    content,
    count=1,
    flags=re.MULTILINE,
)
if count != 1:
    raise SystemExit(f"Expected lite-nas/shared require line not found in {path}")
path.write_text(updated, encoding="utf-8")
PY
}

update_deb_package_versions() {
	local old_version="$1"
	local new_version="$2"
	local path=""

	if [ "$old_version" = "$new_version" ]; then
		log.info "Debian package version unchanged: $old_version"
		return
	fi

	log.pushTask "Updating Debian package versions"

	log.info "Updating $(realpath --relative-to="$LITE_NAS_REPO_ROOT" "$LITE_NAS_VERSION_CONFIG")"
	replace_in_file \
		"$LITE_NAS_VERSION_CONFIG" \
		"LITE_NAS_BASE_VERSION=$old_version" \
		"LITE_NAS_BASE_VERSION=$new_version"

	for path in "${LITE_NAS_DEB_PACKAGE_CHANGELOGS[@]}"; do
		local package_name=""
		package_name="$(basename "$(dirname "$path")")"
		log.info "Updating $(realpath --relative-to="$LITE_NAS_REPO_ROOT" "$path")"
		replace_in_file \
			"$path" \
			"${package_name} ($old_version) unstable; urgency=medium" \
			"${package_name} ($new_version) unstable; urgency=medium"
	done

	log.popTask
}

update_shared_dependency_versions() {
	local old_version="$1"
	local new_version="$2"
	local path=""
	local consumers=()

	if [ "$old_version" = "$new_version" ]; then
		log.info "lite-nas/shared dependency version unchanged: $old_version"
		return
	fi

	mapfile -t consumers < <(shared_consumer_go_mods)
	if [ "${#consumers[@]}" -eq 0 ]; then
		log.error "No service/app go.mod files requiring lite-nas/shared were found."
		exit 1
	fi

	log.pushTask "Updating lite-nas/shared dependency versions"

	for path in "${consumers[@]}"; do
		log.info "Updating $(realpath --relative-to="$LITE_NAS_REPO_ROOT" "$path")"
		replace_shared_version_in_file "$path" "$new_version"
	done

	log.popTask
}

main() {
	if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
		usage
		exit 0
	fi

	if [ "$#" -ne 0 ]; then
		usage >&2
		exit 64
	fi

	cd "$LITE_NAS_REPO_ROOT"

	local deb_current=""
	deb_current="$(current_deb_version)"
	if [ -z "$deb_current" ]; then
		log.error "Unable to determine current Debian package version."
		exit 1
	fi

	local deb_new=""
	deb_new="$(prompt_new_version "DEB" "$deb_current")"

	local shared_current=""
	shared_current="$(current_shared_version)"
	if [ -z "$shared_current" ]; then
		log.error "Unable to determine current lite-nas/shared dependency version."
		exit 1
	fi

	local shared_new=""
	shared_new="$(prompt_new_version "SHARED (applies to all known service/app go.mod files)" "$shared_current")"
	shared_new="$(normalize_go_module_version "$shared_new")"

	update_deb_package_versions "$deb_current" "$deb_new"
	update_shared_dependency_versions "$shared_current" "$shared_new"

	log.info "Debian package version: $deb_current -> $deb_new"
	log.info "lite-nas/shared dependency version: $shared_current -> $shared_new"
}

main "$@"
