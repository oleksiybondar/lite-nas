FROM lite-nas/lite-nas-base:1.0.0

ENV LC_ALL=C

LABEL org.opencontainers.image.title="LiteNAS RBAC Service" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y acl sudo \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# Match the host service account without mounting host password hashes.
RUN printf 'lite-nas-rbac:!:0:0:99999:7:::\n' >> /etc/shadow

COPY rbac-service /usr/libexec/lite-nas/rbac-service

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/rbac-service"]
