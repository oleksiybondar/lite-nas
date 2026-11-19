FROM scratch

LABEL org.lite-nas.origin="lite-nas"

COPY docker-manager /usr/libexec/lite-nas/docker-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/docker-manager"]
