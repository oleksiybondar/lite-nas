FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Operational Safety Automation" \
    org.lite-nas.origin="lite-nas"

COPY operational-safety-automation /usr/libexec/lite-nas/operational-safety-automation

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/operational-safety-automation"]
