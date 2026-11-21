FROM lite-nas/lite-nas-base:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
# Diagnostic ZFS tools live in the image; management commands use host tools.
RUN apt-get update && apt-get install --no-install-recommends -y \
    util-linux=2.41.3-3ubuntu2.2 zfsutils-linux=2.4.1-1ubuntu5.1 \
    && sed -i 's/^lite-nas:/lite-nas-zfs-manager:/' /etc/passwd /etc/group \
    && rm -rf /var/lib/apt/lists/*

COPY zfs-manager /usr/libexec/lite-nas/zfs-manager

USER lite-nas-zfs-manager:lite-nas-zfs-manager
ENTRYPOINT ["/usr/libexec/lite-nas/zfs-manager"]
