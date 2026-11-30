FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Antivirus" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y clamav clamav-freshclam sudo systemd util-linux \
    && grep -Eq '^[[:space:]]*@include common-account[[:space:]]*$' /etc/pam.d/sudo \
    && sed -i '/^[[:space:]]*@include common-account[[:space:]]*$/i account sufficient pam_succeed_if.so user = lite-nas-antivirus' /etc/pam.d/sudo \
    && grep -Fxq 'account sufficient pam_succeed_if.so user = lite-nas-antivirus' /etc/pam.d/sudo \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -m 0755 /etc/sudoers.d

COPY etc/sudoers.d/lite-nas-antivirus /etc/sudoers.d/lite-nas-antivirus

RUN chmod 0440 /etc/sudoers.d/lite-nas-antivirus \
    && visudo -cf /etc/sudoers.d/lite-nas-antivirus

COPY antivirus /usr/libexec/lite-nas/antivirus

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/antivirus"]
