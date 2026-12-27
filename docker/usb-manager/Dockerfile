FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS USB Manager" \
    org.lite-nas.origin="lite-nas"

COPY usb-manager /usr/libexec/lite-nas/usb-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/usb-manager"]
