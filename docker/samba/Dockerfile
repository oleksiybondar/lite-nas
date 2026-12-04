FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Samba" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y samba \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY share-container samba-manager /usr/local/bin/

# Deployment starts the launcher as root for the daemon and drops privileges for the manager.
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/share-container"]
CMD ["samba"]
