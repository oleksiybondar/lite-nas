FROM lite-nas/lite-nas-base:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
RUN sed -i 's/^lite-nas:/lite-nas-firewall-manager:/' /etc/passwd /etc/group
COPY network-managers /usr/libexec/lite-nas/network-managers
ENV GOMEMLIMIT=8MiB GOMAXPROCS=2
USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/network-managers", "rpc", "firewall-manager"]
