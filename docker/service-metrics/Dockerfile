FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Service Metrics" \
    org.lite-nas.origin="lite-nas"

USER 0:0
RUN sed -i 's/^lite-nas:/lite-nas-service-metrics:/' /etc/passwd /etc/group

COPY service-metrics /usr/libexec/lite-nas/service-metrics

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/service-metrics"]
