FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Antivirus" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y clamav clamav-freshclam sudo systemd util-linux \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -m 0755 /etc/sudoers.d \
    && printf '%s\n' \
        'lite-nas-antivirus ALL=(root) NOPASSWD: /usr/bin/systemctl start --no-block lite-nas-antivirus-updater.service' \
        'lite-nas-antivirus ALL=(root) NOPASSWD: /usr/bin/systemctl show --property=ActiveState --value lite-nas-antivirus-updater.service' \
        'lite-nas-antivirus ALL=(root) NOPASSWD: /usr/bin/systemctl show --property=Result --value lite-nas-antivirus-updater.service' \
        'lite-nas-antivirus ALL=(root) NOPASSWD: /usr/bin/clamscan --recursive=yes --cross-fs=no --follow-dir-symlinks=0 --follow-file-symlinks=0 --suppress-ok-results -- *' \
        > /etc/sudoers.d/lite-nas-antivirus \
    && chmod 0440 /etc/sudoers.d/lite-nas-antivirus \
    && visudo -cf /etc/sudoers.d/lite-nas-antivirus

COPY antivirus /usr/libexec/lite-nas/antivirus

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/antivirus"]
