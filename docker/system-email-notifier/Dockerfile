FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS System Email Notifier" \
    org.lite-nas.origin="lite-nas"

COPY system-email-notifier /usr/libexec/lite-nas/system-email-notifier

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/system-email-notifier"]