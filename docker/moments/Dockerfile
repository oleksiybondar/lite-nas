FROM lite-nas/lite-nas-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments API" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

COPY --chown=lite-nas:lite-nas moments /opt/lite-nas/moments

USER 10001:10001
ENTRYPOINT ["/opt/lite-nas/moments"]
