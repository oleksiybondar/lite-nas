FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Process Metrics" \
    org.lite-nas.origin="lite-nas"

COPY process-metrics /usr/libexec/lite-nas/process-metrics

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/process-metrics"]
