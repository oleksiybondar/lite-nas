FROM lite-nas/lite-nas-zfs:1.0.0

LABEL org.opencontainers.image.title="LiteNAS ZFS Metrics" \
    org.lite-nas.origin="lite-nas"

COPY zfs-metrics /usr/libexec/lite-nas/zfs-metrics

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/zfs-metrics"]