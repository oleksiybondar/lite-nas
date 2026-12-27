#!/usr/bin/env bash

# Convert a Debian package version and Moments service component into its Docker tag.
moments.imageTag() {
	local package_version="$1"
	local model_service="$2"
	local image_name="" image_version=""
	case "$model_service" in
	models-base) image_name=lite-nas/moments-models-base ;;
	api) image_name=lite-nas/moments ;;
	media-processor) image_name=lite-nas/moments-media-processor ;;
	captions | vectors | translate) image_name="lite-nas/moments-$model_service" ;;
	*)
		log.error "Unknown Moments model image: $model_service"
		return 64
		;;
	esac
	image_version="$(packageVersion.dockerTag "$package_version")" || return "$?"
	printf '%s:%s\n' "$image_name" "$image_version"
}
