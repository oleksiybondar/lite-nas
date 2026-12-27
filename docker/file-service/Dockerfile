FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS File Service" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y sudo \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# Keep sudo PAM account validation local without mounting host password hashes.
RUN printf 'lite-nas-file-service:!:0:0:99999:7:::\n' >> /etc/shadow

COPY file-service /usr/libexec/lite-nas/file-service
COPY lite-nas-file-writer /usr/libexec/lite-nas/lite-nas-file-writer

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/file-service"]
