FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Journal Manager" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y systemd sudo \
    && update-alternatives --set sudo /usr/bin/sudo.ws \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && sed -i 's/^lite-nas:/lite-nas-journal-manager:/' /etc/passwd /etc/group \
    && printf 'lite-nas-journal-manager:!:20000:0:99999:7:::\n' >> /etc/shadow

COPY sudoers /etc/sudoers.d/lite-nas-journal-manager
RUN chmod 0440 /etc/sudoers.d/lite-nas-journal-manager \
    && visudo -cf /etc/sudoers

COPY journal-manager /usr/libexec/lite-nas/journal-manager
USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/journal-manager"]
