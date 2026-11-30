FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Network Security" \
    org.lite-nas.origin="lite-nas"

COPY network-security /usr/libexec/lite-nas/network-security

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/network-security"]
