FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS NFS" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y nfs-ganesha nfs-ganesha-vfs \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY share-container nfs-manager /usr/local/bin/
COPY management-bus.conf /usr/local/share/lite-nas/nfs-management-bus.conf

# Deployment starts the launcher as root for the daemon and drops privileges for the manager.
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/share-container"]
CMD ["nfs"]
