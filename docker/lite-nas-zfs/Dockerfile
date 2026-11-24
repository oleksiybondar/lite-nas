FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS ZFS runtime" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y \
    util-linux=2.41.3-3ubuntu2.2 zfsutils-linux=2.4.1-1ubuntu5.1 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

USER 10001:10001
