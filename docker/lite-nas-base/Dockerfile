FROM ubuntu:26.04

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS shared runtime base" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
ENV HOME=/tmp

RUN apt-get update \
    && apt-get install --no-install-recommends -y ca-certificates=20260816ubuntu0.26.04.2 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && printf 'lite-nas:x:10001:\n' >> /etc/group \
    && printf 'lite-nas:x:10001:10001:LiteNAS service:/nonexistent:/usr/sbin/nologin\n' >> /etc/passwd

USER 10001:10001
