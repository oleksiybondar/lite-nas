FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS USB Manager" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y usbguard sudo util-linux libpam-modules \
    && grep -Eq '^[[:space:]]*@include common-account[[:space:]]*$' /etc/pam.d/sudo \
    && sed -i '/^[[:space:]]*@include common-account[[:space:]]*$/i account sufficient pam_succeed_if.so user = lite-nas-usb-manager' /etc/pam.d/sudo \
    && grep -Fxq 'account sufficient pam_succeed_if.so user = lite-nas-usb-manager' /etc/pam.d/sudo \
    && sed -i 's/^lite-nas:/lite-nas-usb-manager:/' /etc/passwd /etc/group \
    && install -d -m 0755 /etc/sudoers.d \
        /etc/lite-nas/certificates/transport \
        /etc/lite-nas/certificates/auth \
        /run/usbguard \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

COPY etc/sudoers.d/lite-nas-usb-manager /etc/sudoers.d/lite-nas-usb-manager

RUN chmod 0440 /etc/sudoers.d/lite-nas-usb-manager \
    && visudo -cf /etc/sudoers.d/lite-nas-usb-manager

COPY usb-manager /usr/libexec/lite-nas/usb-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/usb-manager"]
