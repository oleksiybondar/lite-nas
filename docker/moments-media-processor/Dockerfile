FROM lite-nas/lite-nas-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments media processor" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

COPY --chown=lite-nas:lite-nas moments-media-processor /opt/lite-nas/moments-media-processor

USER 0:0
RUN sed -i 's/^lite-nas:/lite-nas-moments-processor:/' /etc/passwd \
    && sed -i 's/^lite-nas:/lite-nas-moments-media-processor:/' /etc/group

USER lite-nas-moments-processor:lite-nas-moments-media-processor
ENTRYPOINT ["/opt/lite-nas/moments-media-processor"]
