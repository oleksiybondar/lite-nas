FROM lite-nas/lite-nas-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments media processor" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

COPY --chown=lite-nas:lite-nas moments-media-processor /opt/lite-nas/moments-media-processor

USER 10001:10001
ENTRYPOINT ["/opt/lite-nas/moments-media-processor"]
