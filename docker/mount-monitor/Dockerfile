FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Mount Monitor" \
    org.lite-nas.origin="lite-nas"

USER 0:0
RUN sed -i 's/^lite-nas:/lite-nas-mount-monitor:/' /etc/passwd /etc/group

COPY mount-monitor /usr/libexec/lite-nas/mount-monitor

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/mount-monitor"]
