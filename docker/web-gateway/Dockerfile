FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Web Gateway" \
    org.lite-nas.origin="lite-nas"

COPY web-gateway /usr/libexec/lite-nas/web-gateway

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/web-gateway"]
