FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Security Automation" \
    org.lite-nas.origin="lite-nas"

COPY security-automation /usr/libexec/lite-nas/security-automation

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/security-automation"]
