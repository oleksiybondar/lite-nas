FROM lite-nas/lite-nas-zfs:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
RUN sed -i 's/^lite-nas:/lite-nas-zfs-manager:/' /etc/passwd /etc/group

COPY zfs-manager /usr/libexec/lite-nas/zfs-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/zfs-manager"]
