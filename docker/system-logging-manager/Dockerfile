FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS System Logging Manager" \
    org.lite-nas.origin="lite-nas"

COPY system-logging-manager /usr/libexec/lite-nas/system-logging-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/system-logging-manager"]