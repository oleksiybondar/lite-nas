FROM lite-nas/lite-nas-base:1.0.0 AS nats-package

LABEL org.opencontainers.image.title="LiteNAS NATS" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y nats-server=2.10.27-1build1 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /etc/nats-server/certificates

USER 100:101

FROM nats-package AS final

USER 100:101

ENTRYPOINT ["/usr/sbin/nats-server"]
CMD ["-c", "/etc/nats-server.conf"]
