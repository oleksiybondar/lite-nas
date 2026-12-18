FROM lite-nas/lite-nas-base:1.0.0 AS nginx-package

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
# Let APT select matching Ubuntu updates within the supported release series.
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y 'nginx=1.28.*' 'util-linux=2.41.*' \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && printf 'lite-nas-nginx:x:10002:\n' >> /etc/group \
    && printf 'lite-nas-nginx:x:10002:10002:LiteNAS Nginx:/nonexistent:/usr/sbin/nologin\n' >> /etc/passwd

USER 10002:10002

FROM nginx-package AS final

LABEL org.opencontainers.image.title="LiteNAS Nginx" \
    org.lite-nas.origin="lite-nas"

USER 10002:10002
ENTRYPOINT ["/usr/sbin/nginx"]
CMD ["-g", "daemon off;"]
