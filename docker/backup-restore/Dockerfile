FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Backup and Restore" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
ENV LITE_NAS_BACKUP_HOST_PREFIX=/mnt/host

USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y ufw \
    && sed -i 's/^lite-nas:/lite-nas-backup-restore:/' /etc/passwd /etc/group \
    && install -d -m 0755 /var/log/lite-nas \
    && ln -s /var/log/backup-restore.log /var/log/lite-nas/backup-restore.log \
    && ln -sfn /mnt/host/etc/ufw/ufw.conf /etc/ufw/ufw.conf \
    && ln -sfn /mnt/host/etc/ufw/sysctl.conf /etc/ufw/sysctl.conf \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY backup-restore /usr/libexec/lite-nas/backup-restore

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/backup-restore"]
