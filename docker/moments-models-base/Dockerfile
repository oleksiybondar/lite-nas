FROM ubuntu:26.04

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments models base" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.moments-base.version="1.0.0" \
    org.lite-nas.origin="lite-nas"

ENV DEBIAN_FRONTEND=noninteractive \
    HF_HUB_OFFLINE=1 \
    TRANSFORMERS_OFFLINE=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONNOUSERSITE=1 \
    OMP_NUM_THREADS=2 \
    HOME=/tmp \
    HF_HOME=/tmp/huggingface

COPY models/base-requirements.txt /tmp/requirements.txt

RUN apt-get update \
    && apt-get install --no-install-recommends -y ca-certificates=20260816ubuntu0.26.04.2 python3=3.14.3-0ubuntu2 python3-pip=25.1.1+dfsg-1ubuntu2 python3-venv=3.14.3-0ubuntu2 python3-numpy=1:2.3.5+ds-3ubuntu1 passwd=1:4.17.4-2ubuntu3 \
    && groupadd --gid 10001 moments-model \
    && useradd --uid 10001 --gid moments-model --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin moments-model \
    && python3 -m venv --system-site-packages /opt/lite-nas-models \
    && /opt/lite-nas-models/bin/pip install --no-cache-dir --disable-pip-version-check -r /tmp/requirements.txt \
    && rm /tmp/requirements.txt \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && /opt/lite-nas-models/bin/pip --version \
    && /opt/lite-nas-models/bin/python -c 'import huggingface_hub, nats, numpy, onnxruntime, transformers'

USER 10001:10001
