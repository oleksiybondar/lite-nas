FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS Stream Service" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
USER 0:0
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y \
        ffmpeg libheif-examples libheif-plugin-libde265 sudo \
    && ffmpeg -hide_banner -encoders 2>/dev/null | grep libx264 >/dev/null \
    && test -x /usr/bin/ffprobe \
    && heif-dec --list-decoders 2>/dev/null | grep libde265 >/dev/null \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# Keep sudo PAM account validation local without mounting host password hashes.
RUN printf 'lite-nas-stream-service:!:0:0:99999:7:::\n' >> /etc/shadow

COPY stream-service /usr/libexec/lite-nas/stream-service

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/stream-service"]
