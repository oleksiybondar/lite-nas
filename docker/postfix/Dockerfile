FROM lite-nas/lite-nas-base:1.0.0 AS postfix-package

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y \
        postfix=3.10.6-4ubuntu2.2 \
        libsasl2-modules \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && postfix check

USER 100:101

FROM postfix-package AS final

LABEL org.opencontainers.image.title="LiteNAS Postfix" \
    org.lite-nas.origin="lite-nas"

USER 100:101
ENTRYPOINT ["/usr/sbin/postfix"]
CMD ["start-fg"]
