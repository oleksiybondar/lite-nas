FROM lite-nas/moments-models-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments PyTorch runtime" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y python3-torch=2.9.1+dfsg-1~exp1ubuntu2 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

USER 10001:10001
