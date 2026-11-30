#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/logger.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/sudo-guard.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/tool-paths.sh"

ANTLR_VERSION="4.13.2"
ANTLR_JAR_DIR="$REPO_ROOT/.bin/antlr4"
ANTLR_JAR_FILE="$ANTLR_JAR_DIR/antlr-$ANTLR_VERSION-complete.jar"
ANTLR_JAR_URL="https://www.antlr.org/download/antlr-$ANTLR_VERSION-complete.jar"
HADOLINT_VERSION="2.15.1"

sudo.guard.requireRoot "scripts/install-dev-dependencies.sh"

run_as_user() {
	if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != "root" ]; then
		local user_home
		user_home="$(getent passwd "$SUDO_USER" | cut -d: -f6)"
		sudo -H -u "$SUDO_USER" env HOME="$user_home" GOBIN="$GOBIN" PATH="$PATH" "$@"
	else
		"$@"
	fi
}

ensure_user_writable_directory() {
	local directory="$1"

	mkdir -p "$directory"

	if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != "root" ]; then
		chown "$SUDO_USER:$(id -gn "$SUDO_USER")" "$directory"
	fi
}

install_go_tool_if_missing() {
	local binary_name="$1"
	local package_spec="$2"

	if [ -x "$GOBIN/$binary_name" ]; then
		log.info "Keeping existing Go tool: $binary_name"
		return 0
	fi

	run_as_user go install "$package_spec"
}

install_hadolint() {
	local asset url temporary_file
	if [ -x "$GOBIN/hadolint" ] && "$GOBIN/hadolint" --version | grep -Fq "$HADOLINT_VERSION"; then
		log.info "Keeping existing local Hadolint $HADOLINT_VERSION."
		return 0
	fi

	case "$(uname -s)/$(uname -m)" in
	Linux/x86_64) asset="hadolint-linux-x86_64" ;;
	Linux/aarch64 | Linux/arm64) asset="hadolint-linux-arm64" ;;
	Darwin/x86_64) asset="hadolint-macos-x86_64" ;;
	Darwin/arm64) asset="hadolint-macos-arm64" ;;
	*)
		log.error "Hadolint $HADOLINT_VERSION has no configured binary for $(uname -s)/$(uname -m)."
		return 1
		;;
	esac

	ensure_user_writable_directory "$GOBIN"
	temporary_file="$(run_as_user mktemp "$GOBIN/hadolint.XXXXXX")"
	url="https://github.com/hadolint/hadolint/releases/download/v$HADOLINT_VERSION/$asset"
	if ! run_as_user curl -fsSL "$url" -o "$temporary_file"; then
		run_as_user rm -f -- "$temporary_file"
		log.error "Could not download Hadolint $HADOLINT_VERSION."
		return 1
	fi
	run_as_user chmod 0755 "$temporary_file"
	run_as_user mv -f -- "$temporary_file" "$GOBIN/hadolint"
	"$GOBIN/hadolint" --version | grep -Fq "$HADOLINT_VERSION"
}

install_apt_packages() {
	if ! command -v apt-get >/dev/null 2>&1; then
		cat <<'MSG' >&2
Missing required base tooling, and apt-get is not available.

Install Node.js, npm, Go, shellcheck, shfmt, Java runtime, curl, and Debian packaging tools manually, then re-run this script.
On macOS, use Homebrew:
  brew install hadolint node go shellcheck shfmt actionlint
MSG
		exit 1
	fi

	log.pushTask "Installing Debian/Ubuntu base packages"
	apt-get update
	if ! apt-get install -y git curl nodejs npm golang-go shellcheck shfmt lintian debconf gcc libc6-dev libpam0g-dev python3 python3-venv default-jre-headless; then
		log.warn "Could not install shfmt with apt-get; it will be installed with go install instead."
		apt-get install -y git curl nodejs npm golang-go shellcheck lintian debconf gcc libc6-dev libpam0g-dev python3 python3-venv default-jre-headless
	fi
	log.popTask
}

has_pam_development_headers() {
	if ! command -v gcc >/dev/null 2>&1; then
		return 1
	fi

	printf '#include <security/pam_appl.h>\n' |
		gcc -x c -fsyntax-only - >/dev/null 2>&1
}

missing_base_tools=()
for tool in node npm go shellcheck shfmt gcc python3 java curl; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		missing_base_tools+=("$tool")
	fi
done

missing_dev_components=()

if ! has_pam_development_headers; then
	missing_dev_components+=("libpam0g-dev")
fi

if [ "${#missing_base_tools[@]}" -gt 0 ] || [ "${#missing_dev_components[@]}" -gt 0 ]; then
	log.info "Missing base tooling: ${missing_base_tools[*]}"
	if [ "${#missing_dev_components[@]}" -gt 0 ]; then
		log.info "Missing development components: ${missing_dev_components[*]}"
	fi
	install_apt_packages
fi

log.pushTask "Checking base tooling"
for tool in node npm go shellcheck shfmt gcc python3 java curl; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		log.error "Missing required command after installation attempt: $tool"
		exit 1
	fi
done
log.popTask

log.pushTask "Checking PAM build dependencies"
if ! has_pam_development_headers; then
	log.error "Missing PAM development headers after installation attempt: security/pam_appl.h"
	exit 1
fi
log.popTask

log.pushTask "Installing Node developer dependencies"
run_as_user npm install
log.popTask

log.pushTask "Installing Go developer tools"
ensure_user_writable_directory "$GOBIN"
install_go_tool_if_missing "gofumpt" "mvdan.cc/gofumpt@latest"
install_go_tool_if_missing "goimports" "golang.org/x/tools/cmd/goimports@latest"
install_go_tool_if_missing "golangci-lint" "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
install_go_tool_if_missing "actionlint" "github.com/rhysd/actionlint/cmd/actionlint@latest"
install_go_tool_if_missing "shfmt" "mvdan.cc/sh/v3/cmd/shfmt@latest"
log.popTask

log.pushTask "Installing local Hadolint"
install_hadolint
log.popTask

log.pushTask "Installing Python developer tools"
if [ ! -f "$REPO_ROOT/.venv/bin/pip" ]; then
	rm -rf "$REPO_ROOT/.venv"
	run_as_user python3 -m venv "$REPO_ROOT/.venv"
fi
if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != "root" ]; then
	chown -R "$SUDO_USER:$(id -gn "$SUDO_USER")" "$REPO_ROOT/.venv"
fi
run_as_user "$REPO_ROOT/.venv/bin/pip" install --quiet -r "$REPO_ROOT/tests/requirements.txt"
log.popTask

log.pushTask "Installing Playwright runtime dependencies"
"$REPO_ROOT/.venv/bin/playwright" install-deps
run_as_user "$REPO_ROOT/.venv/bin/playwright" install chromium
log.popTask

log.pushTask "Installing Git hooks"
run_as_user npx lefthook install
log.popTask

log.pushTask "Preparing ANTLR toolchain"
ensure_user_writable_directory "$ANTLR_JAR_DIR"
if [ ! -f "$ANTLR_JAR_FILE" ]; then
	run_as_user curl -fsSL "$ANTLR_JAR_URL" -o "$ANTLR_JAR_FILE"
fi
log.popTask

log.info "Developer tooling is installed."
log.info "Repo-local Go tools are installed in ${GOBIN}."
log.info "Add ${GOBIN} to PATH for direct shell usage, or use the repository scripts."
