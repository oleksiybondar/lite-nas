FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Services Manager" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y systemd sudo util-linux libpam-modules \
    && grep -Eq '^[[:space:]]*@include common-account[[:space:]]*$' /etc/pam.d/sudo \
    && sed -i '/^[[:space:]]*@include common-account[[:space:]]*$/i account sufficient pam_succeed_if.so user = lite-nas-services-manager' /etc/pam.d/sudo \
    && grep -Fxq 'account sufficient pam_succeed_if.so user = lite-nas-services-manager' /etc/pam.d/sudo \
    && sed -i 's/^lite-nas:/lite-nas-services-manager:/' /etc/passwd /etc/group \
    && install -d -m 0755 /etc/sudoers.d /run/sudo /var/lib/sudo /var/db/sudo \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY sudoers.d/lite-nas-services-manager /etc/sudoers.d/lite-nas-services-manager

RUN chmod 0440 /etc/sudoers.d/lite-nas-services-manager \
    && visudo -cf /etc/sudoers.d/lite-nas-services-manager

COPY services-manager /usr/libexec/lite-nas/services-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/services-manager"]
