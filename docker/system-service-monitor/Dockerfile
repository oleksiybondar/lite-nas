FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS System Service Monitor" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y systemd \
    && sed -i 's/^lite-nas:/lite-nas-system-service-monitor:/' /etc/passwd /etc/group \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY system-service-monitor /usr/libexec/lite-nas/system-service-monitor

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/system-service-monitor"]
