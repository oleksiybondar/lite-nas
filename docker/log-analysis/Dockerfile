FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Log Analysis" \
    org.lite-nas.origin="lite-nas"

COPY log-analysis /usr/libexec/lite-nas/log-analysis

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/log-analysis"]