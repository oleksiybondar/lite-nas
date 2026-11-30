FROM scratch

LABEL org.lite-nas.origin="lite-nas"

COPY passwd /etc/passwd
COPY group /etc/group
COPY docker-manager /usr/libexec/lite-nas/docker-manager

USER lite-nas-docker-manager:lite-nas-docker-manager
# A scratch image has no shell; the direct entrypoint preserves exit status.
ENTRYPOINT ["/usr/libexec/lite-nas/docker-manager"]
