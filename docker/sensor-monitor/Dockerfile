FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Sensor Monitor" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
ARG TARGETARCH
USER 0:0
RUN if [ "$TARGETARCH" = "arm64" ]; then \
        timeout -k 10s 900s apt-get update \
        && timeout -k 10s 900s apt-get install --no-install-recommends -y raspi-utils-core \
        && apt-get clean \
        && rm -rf /var/lib/apt/lists/*; \
    fi

COPY sensor-monitor /usr/libexec/lite-nas/sensor-monitor

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/sensor-monitor"]
