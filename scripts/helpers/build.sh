#!/usr/bin/env bash

if [ -n "${LITE_NAS_BUILD_HELPERS_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_BUILD_HELPERS_LOADED=1

build.resolveTargetArch() {
	go env GOARCH
}

build.prepareOutputPath() {
	local output_path="$1"
	local default_dir="$2"
	local binary_name="$3"

	if [ -n "$output_path" ]; then
		if [ "${output_path#/}" = "$output_path" ]; then
			printf '%s/%s\n' "$LITE_NAS_REPO_ROOT" "$output_path"
			return 0
		fi
		printf '%s\n' "$output_path"
		return 0
	fi

	local target_arch
	target_arch="$(build.resolveTargetArch)"
	printf '%s/.build/%s/linux-%s/%s\n' \
		"$LITE_NAS_REPO_ROOT" \
		"$default_dir" \
		"$target_arch" \
		"$binary_name"
}

# Clean repository-local outputs once before a top-level build or deployment.
# Nested build and package scripts inherit the marker and leave in-progress
# artifacts untouched.
build.cleanLocalArtifactsOnce() {
	local preserve_path="${1:-}"
	if [ "${LITE_NAS_CLEANED_REPO_ROOT:-}" = "$LITE_NAS_REPO_ROOT" ]; then
		return 0
	fi
	if [ -n "$preserve_path" ]; then
		"$LITE_NAS_REPO_ROOT/scripts/cleanup-local-builds.sh" --preserve "$preserve_path"
	else
		"$LITE_NAS_REPO_ROOT/scripts/cleanup-local-builds.sh"
	fi
	export LITE_NAS_CLEANED_REPO_ROOT="$LITE_NAS_REPO_ROOT"
}

build.prepareGoCache() {
	local default_cache_root="${XDG_CACHE_HOME:-$LITE_NAS_REPO_ROOT/.cache}/lite-nas"

	export GOCACHE="${GOCACHE:-$default_cache_root/go-build-$(id -u)}"
	mkdir -p "$GOCACHE"
}

build.goBinary() {
	local task_name="$1"
	local module_dir="$2"
	local output_path="$3"
	local cgo_enabled="$4"
	local target_arch="$5"
	local build_flags=()

	if [ "$cgo_enabled" = "1" ]; then
		build_flags+=("-buildmode=pie")
	fi

	log.pushTask "Building ${task_name} binary for linux/${target_arch}"
	(
		cd "$module_dir" || exit 1
		CGO_ENABLED="$cgo_enabled" GOOS=linux GOARCH="$target_arch" go build "${build_flags[@]}" \
			-ldflags="-s -w" \
			-o "$output_path" .
	)
	log.popTask

	log.info "Built binary: $output_path"
}
