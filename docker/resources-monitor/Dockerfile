FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Resources Monitor" \
    org.lite-nas.origin="lite-nas"

COPY resources-monitor /usr/libexec/lite-nas/resources-monitor

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/resources-monitor"]
