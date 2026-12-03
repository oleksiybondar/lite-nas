#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/nginx.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/nginx-container.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/moments-image.sh"

# Installs the loopback Moments API and its independently served browser assets.
deploy.moments.deploy() {
	local assets_source="$1"
	local should_start="${2:-1}"
	local model_images_archive="${3:-}"
	local package_version="${LITE_NAS_PACKAGE_VERSION:-$(packageVersion.localAlpha)}"
	local api_image_tag="${4:-$(moments.imageTag "$package_version" api)}"
	local processor_image_tag="${5:-$(moments.imageTag "$package_version" media-processor)}"
	local captions_image_tag="${6:-$(moments.imageTag "$package_version" captions)}"
	local vectors_image_tag="${7:-$(moments.imageTag "$package_version" vectors)}"
	local translate_image_tag="${8:-$(moments.imageTag "$package_version" translate)}"
	log.requireCommand setfacl "Install acl and retry the Moments deployment."
	assets_source="$(realpath -- "$assets_source")"
	if [ -f "$model_images_archive" ]; then
		model_images_archive="$(realpath -- "$model_images_archive")"
	fi

	if [ ! -f "$assets_source/index.html" ] || [ ! -d "$assets_source/assets" ] || [ ! -f "$model_images_archive" ]; then
		log.error "Missing Moments frontend assets or image archive."
		exit 1
	fi

	deploy.ensureSystemGroup lite-nas-moments "Moments service group"
	deploy.ensureSystemGroup lite-nas-moments-media-processor "Moments media processor service group"
	deploy.ensureSystemGroup lite-nas-moments-captions "Moments captions service group"
	deploy.ensureSystemGroup lite-nas-moments-vectors "Moments vectors service group"
	deploy.ensureSystemGroup lite-nas-moments-translate "Moments translation service group"
	if ! id lite-nas-moments >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid lite-nas-moments --groups lite-nas lite-nas-moments
	fi
	local model_user model_group
	for model_user in lite-nas-moments-processor lite-nas-moments-captions lite-nas-moments-vectors lite-nas-moments-translate; do
		model_group="$model_user"
		if [ "$model_user" = lite-nas-moments-processor ]; then
			model_group=lite-nas-moments-media-processor
		fi
		if ! id "$model_user" >/dev/null 2>&1; then
			useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$model_group" "$model_user" || return 1
		fi
	done
	deploy.moments.writeModelGroupEnvironment lite-nas-moments /etc/lite-nas/moments.env "$api_image_tag" || return 1
	deploy.moments.writeModelGroupEnvironment lite-nas-moments-media-processor /etc/lite-nas/moments-media-processor.env "$processor_image_tag" lite-nas-moments-processor || return 1
	deploy.moments.writeModelGroupEnvironment lite-nas-moments-captions /etc/lite-nas/moments-captions.env "$captions_image_tag" || return 1
	deploy.moments.writeModelGroupEnvironment lite-nas-moments-vectors /etc/lite-nas/moments-vectors.env "$vectors_image_tag" || return 1
	deploy.moments.writeModelGroupEnvironment lite-nas-moments-translate /etc/lite-nas/moments-translate.env "$translate_image_tag" || return 1
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/moments.conf" /etc/lite-nas/moments.conf \
		lite-nas-moments lite-nas
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/moments-media-processor.conf" /etc/lite-nas/moments-media-processor.conf \
		root lite-nas-moments-media-processor || return 1
	# Merged upgrades retain the old stderr default; move that default to the
	# mounted host log and require its configured path to match the file mount.
	sed -i 's/^output=stderr$/output=file/' /etc/lite-nas/moments-media-processor.conf || return 1
	if ! grep -Fxq 'output=file' /etc/lite-nas/moments-media-processor.conf ||
		! grep -Fxq 'file_path=/var/log/lite-nas/moments-media-processor.log' /etc/lite-nas/moments-media-processor.conf; then
		log.error "Moments media processor logging must use its host file mount."
		return 1
	fi
	# Existing configs can retain ACL entries for an unrelated group across upgrades.
	# Only the processor group needs to read this container-mounted config.
	setfacl -b /etc/lite-nas/moments-media-processor.conf || return 1
	chown root:lite-nas-moments-media-processor /etc/lite-nas/moments-media-processor.conf || return 1
	chmod 0640 /etc/lite-nas/moments-media-processor.conf || return 1
	setfacl -m g:lite-nas-moments-captions:r,g:lite-nas-moments-vectors:r,g:lite-nas-moments-translate:r /etc/lite-nas/moments.conf
	install -d -m 0750 -o lite-nas-moments -g lite-nas-moments /var/lib/lite-nas/moments
	install -d -m 0750 -o lite-nas-moments -g lite-nas-moments /var/lib/lite-nas/moments/thumbnails
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas || return 1
	local log_path log_owner log_group
	for log_path in \
		/var/log/lite-nas/moments.log \
		/var/log/lite-nas/moments-media-processor.log \
		/var/log/lite-nas/moments-captions.log \
		/var/log/lite-nas/moments-vectors.log \
		/var/log/lite-nas/moments-translate.log; do
		if [ -L "$log_path" ] || { [ -e "$log_path" ] && [ ! -f "$log_path" ]; }; then
			log.error "Expected a regular host log file: $log_path"
			return 1
		fi
		log_owner=lite-nas-moments
		log_group=lite-nas-moments
		if [ "$log_path" = /var/log/lite-nas/moments-media-processor.log ]; then
			log_owner=lite-nas-moments-processor
			log_group=lite-nas-moments-media-processor
		elif [ "$log_path" = /var/log/lite-nas/moments-captions.log ]; then
			log_owner=lite-nas-moments-captions
			log_group=lite-nas-moments-captions
		elif [ "$log_path" = /var/log/lite-nas/moments-vectors.log ]; then
			log_owner=lite-nas-moments-vectors
			log_group=lite-nas-moments-vectors
		elif [ "$log_path" = /var/log/lite-nas/moments-translate.log ]; then
			log_owner=lite-nas-moments-translate
			log_group=lite-nas-moments-translate
		fi
		if [ ! -e "$log_path" ]; then
			install -m 0640 -o "$log_owner" -g "$log_group" /dev/null "$log_path" || return 1
		fi
		chown "$log_owner:$log_group" "$log_path" || return 1
		chmod 0640 "$log_path" || return 1
		if getent passwd syslog >/dev/null; then
			setfacl -m u:syslog:r "$log_path" || return 1
		fi
	done
	local model_slice
	for model_slice in system-lite_nas_moments_models{,-translate,-vectors,-captions}.slice; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$model_slice" \
			"/etc/systemd/system/$model_slice" || return 1
	done
	deploy.containerizedGoService.installResourceSlice moments /etc/systemd/system || return 1
	deploy.containerizedGoService.installResourceSlice moments-media-processor /etc/systemd/system || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-moments.service" /etc/systemd/system/lite-nas-moments.service || return 1
	# Remove the obsolete launcher quota written by previous deployments.
	rm -f /etc/systemd/system/lite-nas-moments.service.d/200-percent-total-cpu.conf || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-moments-media-processor.service" /etc/systemd/system/lite-nas-moments-media-processor.service
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-moments-captions.service" /etc/systemd/system/lite-nas-moments-captions.service
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-moments-vectors.service" /etc/systemd/system/lite-nas-moments-vectors.service
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-moments-translate.service" /etc/systemd/system/lite-nas-moments-translate.service
	if [ "$should_start" = "1" ] && deploy.hasUsableSystemd; then
		systemctl daemon-reload || return 1
	fi

	install -d -m 0755 /usr/share/lite-nas/moments /usr/share/lite-nas/nginx
	cp -R "$assets_source/." /usr/share/lite-nas/moments/
	local place_data_source="$LITE_NAS_REPO_ROOT/services/moments/data/cities1000.zip"
	if [ -f "$place_data_source" ]; then
		install -m 0644 "$place_data_source" /usr/share/lite-nas/moments/cities1000.zip
		install -m 0644 "$LITE_NAS_REPO_ROOT/services/moments/data/README.md" /usr/share/lite-nas/moments/GEONAMES-ATTRIBUTION.md
	elif [ ! -f /usr/share/lite-nas/moments/cities1000.zip ]; then
		log.error "Moments offline city data is missing"
		return 1
	fi
	find /usr/share/lite-nas/moments -type d -exec chmod 0755 {} +
	find /usr/share/lite-nas/moments -type f -exec chmod 0644 {} +
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != "1" ]; then
		local -a migration_args=(
			install --service moments --archive "$model_images_archive"
			--image-tag "$api_image_tag"
			--image-tag "$processor_image_tag"
			--image-tag "$captions_image_tag"
			--image-tag "$vectors_image_tag"
			--image-tag "$translate_image_tag"
			--stop-unit lite-nas-moments.service
			--stop-unit lite-nas-moments-media-processor.service
			--stop-unit lite-nas-moments-captions.service
			--stop-unit lite-nas-moments-vectors.service
			--stop-unit lite-nas-moments-translate.service
			--legacy-path /usr/local/lib/lite-nas/moments/caption-venv
			--legacy-path /usr/libexec/lite-nas/moments
			--legacy-path /usr/local/lib/lite-nas/moments/embedding-venv
			--legacy-path /usr/share/lite-nas/moments/caption_image.py
			--legacy-path /usr/share/lite-nas/moments/embed_text.py
			--legacy-path /usr/share/lite-nas/moments/install_caption_model.py
			--legacy-path /usr/share/lite-nas/moments/install_embedding_model.py
			--legacy-path /usr/share/lite-nas/moments/install_e5_model.py
			--dependency python3-pil
			--dependency python3-torch
			--dependency python3-venv
			--dependency python3-pip
			--dependency python3-numpy
			--dependency python3-onnxruntime
		)
		"$LITE_NAS_REPO_ROOT/scripts/deploy/containerized-service-migration.sh" "${migration_args[@]}" || return 1
		deploy.moments.removeLegacyAppArmorProfile || return 1
		if ! deploy.moments.installCaptionModel "$captions_image_tag"; then
			log.warn "BLIP caption setup failed; Moments will keep scanning media without generated captions."
		fi
		if ! deploy.moments.installEmbeddingModel "$vectors_image_tag"; then
			log.warn "Semantic model setup failed; Moments will continue using text search."
		fi
		if ! deploy.moments.installTranslationModel "$translate_image_tag"; then
			log.warn "Translation model setup failed; Moments will retain original metadata."
		fi
	fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nginx-certificates.sh" --if-missing
	deploy.nginx.deploy 0
	deploy.nginxContainer.deploy 0
	if [ "$should_start" = "1" ]; then
		deploy.nginx.ensureCertificateAssets
		deploy.nginx.validateConfig
		deploy.moments.enableAndStart
		deploy.nginx.enableAndStart
		deploy.moments.removeOldImages "$api_image_tag" "$processor_image_tag" "$captions_image_tag" "$vectors_image_tag" "$translate_image_tag"
	fi
}

# Unload the obsolete host-binary profile after migration has stopped its unit.
deploy.moments.removeLegacyAppArmorProfile() {
	local legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.moments
	local loaded_profiles=/sys/kernel/security/apparmor/profiles
	[ -f "$legacy_profile" ] || return 0
	if [ -r "$loaded_profiles" ]; then
		if grep -q '^/usr/libexec/lite-nas/moments (' "$loaded_profiles"; then
			apparmor_parser -R -I /etc/apparmor.d "$legacy_profile" || return 1
		else
			case "$?" in
			1) ;;
			*)
				log.error "Could not inspect loaded AppArmor profiles."
				return 1
				;;
			esac
		fi
	else
		apparmor_parser -R -I /etc/apparmor.d "$legacy_profile" || return 1
	fi
	log.info "Removing obsolete Moments host AppArmor profile."
	rm -f -- "$legacy_profile"
}

# Remove obsolete Moments image tags after their replacement services have started.
deploy.moments.removeOldImages() {
	local api_image_tag="$1"
	local processor_image_tag="$2"
	local captions_image_tag="$3"
	local vectors_image_tag="$4"
	local translate_image_tag="$5"
	local image_references=""
	local image_tag=""
	if [[ ! "$api_image_tag" =~ ^lite-nas/moments:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] ||
		[[ ! "$processor_image_tag" =~ ^lite-nas/moments-media-processor:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] ||
		[[ ! "$captions_image_tag" =~ ^lite-nas/moments-captions:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] ||
		[[ ! "$vectors_image_tag" =~ ^lite-nas/moments-vectors:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] ||
		[[ ! "$translate_image_tag" =~ ^lite-nas/moments-translate:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
		log.warn "Skipping Moments Docker image cleanup because the active image tags are invalid."
		return 0
	fi
	if ! docker image inspect "$api_image_tag" "$processor_image_tag" "$captions_image_tag" "$vectors_image_tag" "$translate_image_tag" >/dev/null; then
		log.warn "Skipping Moments Docker image cleanup because an active image is missing."
		return 0
	fi
	if ! image_references="$(docker image ls --format '{{.Repository}}:{{.Tag}}')"; then
		log.warn "Could not list Docker images for Moments cleanup."
		return 0
	fi
	while IFS= read -r image_tag; do
		if [[ ! "$image_tag" =~ ^lite-nas/(lite-nas-base|moments|moments-(models-base|models-pytorch|media-processor|captions|vectors|translate)):[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
			continue
		fi
		case "$image_tag" in
		"$api_image_tag" | "$processor_image_tag" | "$captions_image_tag" | "$vectors_image_tag" | "$translate_image_tag") continue ;;
		esac
		if ! docker image rm -- "$image_tag"; then
			log.warn "Could not remove obsolete Moments Docker image $image_tag."
		fi
	done <<<"$image_references"
}

# Store host service IDs for Docker's runtime user and group mapping.
deploy.moments.writeModelGroupEnvironment() {
	local group_name="$1"
	local environment_file="$2"
	local model_image_tag="$3"
	local user_name="${4:-$group_name}"
	local group_id user_id primary_group_id litenas_group_id temporary_file
	if [[ ! "$model_image_tag" =~ ^lite-nas/moments(-(media-processor|captions|vectors|translate))?:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
		log.error "Invalid Moments Docker image tag."
		return 64
	fi
	group_id="$(getent group "$group_name" | cut -d: -f3)" || return 1
	case "$group_id" in
	'' | *[!0-9]*)
		log.error "Could not resolve numeric group ID for $group_name."
		return 1
		;;
	esac
	user_id="$(id -u "$user_name")" || return 1
	primary_group_id="$(id -g "$user_name")" || return 1
	if [[ ! "$user_id" =~ ^[0-9]+$ ]] || [ "$user_id" = 0 ]; then
		return 1
	fi
	if [ "$primary_group_id" != "$group_id" ]; then
		log.error "Primary group for $user_name does not match $group_name."
		return 1
	fi
	temporary_file="$(mktemp)" || return 1
	if ! printf 'MODEL_USER_ID=%s\nMODEL_GROUP_ID=%s\nMODEL_IMAGE=%s\n' "$user_id" "$group_id" "$model_image_tag" >"$temporary_file"; then
		rm -f -- "$temporary_file"
		return 1
	fi
	if [ "$group_name" = lite-nas-moments ]; then
		litenas_group_id="$(getent group lite-nas | cut -d: -f3)" || {
			rm -f -- "$temporary_file"
			return 1
		}
		if [[ ! "$litenas_group_id" =~ ^[0-9]+$ ]]; then
			rm -f -- "$temporary_file"
			return 1
		fi
		if ! printf 'LITE_NAS_GROUP_ID=%s\n' "$litenas_group_id" >>"$temporary_file"; then
			rm -f -- "$temporary_file"
			return 1
		fi
	fi
	if ! install -D -m 0600 -o root -g root "$temporary_file" "$environment_file"; then
		rm -f -- "$temporary_file"
		return 1
	fi
	rm -f -- "$temporary_file"
}

# Runs a pinned model downloader from its versioned image with only the target paths mounted.
deploy.moments.runModelInstaller() {
	local image_tag="$1"
	local installer="$2"
	local model_dir="$3"
	local legacy_model_dir="${4:-}"
	local tmpfs_options="/tmp:rw,noexec,nosuid,nodev,size=512m"
	local -a docker_args
	docker_args+=(--rm)
	docker_args+=(--network host)
	docker_args+=(--read-only)
	docker_args+=(--cap-drop=ALL)
	docker_args+=(--cap-add=CHOWN)
	docker_args+=(--cap-add=FOWNER)
	docker_args+=(--security-opt=no-new-privileges)
	docker_args+=(--pids-limit=64)
	docker_args+=(--memory=2500m)
	docker_args+=(--cpus=1.0)
	docker_args+=(--user 0:0)
	docker_args+=(--tmpfs "$tmpfs_options")
	docker_args+=(--env HF_HUB_OFFLINE=0)
	docker_args+=(--env TRANSFORMERS_OFFLINE=0)
	docker_args+=(--volume "$model_dir:/model")
	local -a installer_args=("$installer" /model)
	if [ -n "$legacy_model_dir" ] && [ -d "$legacy_model_dir" ] && [ ! -L "$legacy_model_dir" ]; then
		docker_args+=(--volume "$legacy_model_dir:/legacy:ro")
		installer_args+=(/legacy)
	fi
	docker run "${docker_args[@]}" \
		--entrypoint /opt/lite-nas-models/bin/python \
		"$image_tag" "${installer_args[@]}"
}

# Downloads pinned caption weights from the captions image while preserving the host model path.
deploy.moments.installCaptionModel() {
	local image_tag="$1"
	local model_dir=/usr/local/lib/lite-nas/moments/blip-model
	local legacy_model_dir=/var/lib/lite-nas/moments/blip-model
	install -d -m 0750 -o root -g lite-nas-moments-captions "$model_dir" || return 1
	deploy.moments.runModelInstaller "$image_tag" /opt/lite-nas/install_caption_model.py "$model_dir" "$legacy_model_dir" || return 1
	chown -R root:lite-nas-moments-captions "$model_dir" || return 1
	find "$model_dir" -type d -exec chmod 0750 {} + || return 1
	find "$model_dir" -type f -exec chmod 0640 {} + || return 1
}

# Downloads pinned vector weights through the vectors image and validates inference in that image.
deploy.moments.installEmbeddingModel() {
	local image_tag="$1"
	local model_dir=/usr/local/lib/lite-nas/moments/embeddinggemma-model
	local e5_dir=/usr/local/lib/lite-nas/moments/e5-model
	local directory installer model
	for model in e5 embeddinggemma; do
		if [ "$model" = e5 ]; then
			directory="$e5_dir"
			installer=/opt/lite-nas/install_e5_model.py
		else
			directory="$model_dir"
			installer=/opt/lite-nas/install_embedding_model.py
		fi
		install -d -m 2770 -o root -g lite-nas-moments-vectors "$directory" || return 1
		deploy.moments.runModelInstaller "$image_tag" "$installer" "$directory" || return 1
		chown -R root:lite-nas-moments-vectors "$directory" || return 1
		find "$directory" -type d -exec chmod 2770 {} + || return 1
		find "$directory" -type f -exec chmod 0660 {} + || return 1
		deploy.moments.smokeTestEmbedding "$image_tag" "$directory" "$model" || return 1
	done
}

# Install the four offline OPUS direction models for the translation container.
deploy.moments.installTranslationModel() {
	local image_tag="$1"
	local model_dir=/usr/local/lib/lite-nas/moments/opus-model
	install -d -m 0750 -o root -g lite-nas-moments-translate "$model_dir" || return 1
	deploy.moments.runModelInstaller "$image_tag" /opt/lite-nas/install_translation_models.py "$model_dir" || return 1
	chown -R root:lite-nas-moments-translate "$model_dir" || return 1
	find "$model_dir" -type d -exec chmod 0750 {} + || return 1
	find "$model_dir" -type f -exec chmod 0640 {} + || return 1
}

# Runs real inference in the vectors image without giving it network access.
deploy.moments.smokeTestEmbedding() {
	local image_tag="$1"
	local model_dir="$2"
	local model="$3"
	local model_group_id model_user_id
	local container_model_dir=/usr/local/lib/lite-nas/moments/e5-model
	if [ "$model" = embeddinggemma ]; then
		container_model_dir=/usr/local/lib/lite-nas/moments/embeddinggemma-model
	fi
	model_group_id="$(getent group lite-nas-moments-vectors | cut -d: -f3)" || return 1
	model_user_id="$(id -u lite-nas-moments-vectors)" || return 1
	docker run --rm --network none --read-only --cap-drop=ALL \
		--security-opt=no-new-privileges --pids-limit=64 --memory=2500m --cpus=1.0 \
		--tmpfs /tmp:rw,noexec,nosuid,nodev,size=128m --user "$model_user_id:$model_group_id" \
		--volume "$model_dir:$container_model_dir:ro" \
		--entrypoint /opt/lite-nas-models/bin/python \
		"$image_tag" /opt/lite-nas/smoke_embedding_model.py "$model"
}

# Enable the model workers and the Moments API.
deploy.moments.enableAndStart() {
	if deploy.hasUsableSystemd; then
		systemctl daemon-reload || return 1
		deploy.enableAndRefreshService lite-nas-moments-media-processor.service || return 1
		deploy.enableAndRefreshService lite-nas-moments-captions.service || return 1
		deploy.enableAndRefreshService lite-nas-moments-vectors.service || return 1
		deploy.enableAndRefreshService lite-nas-moments-translate.service || return 1
	fi
	deploy.enableAndRefreshService lite-nas-moments.service
}
