FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Network Metrics" \
    org.lite-nas.origin="lite-nas"

COPY network-metrics /usr/libexec/lite-nas/network-metrics

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/network-metrics"]