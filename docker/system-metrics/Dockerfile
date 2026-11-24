FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS System Metrics" \
    org.lite-nas.origin="lite-nas"

COPY system-metrics /usr/libexec/lite-nas/system-metrics

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/system-metrics"]