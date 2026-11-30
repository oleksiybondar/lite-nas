FROM lite-nas/lite-nas-base:1.0.0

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

USER 0:0
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y python3=3.14.3-0ubuntu2 python3-pip=25.1.1+dfsg-1ubuntu2 python3-venv=3.14.3-0ubuntu2 python3-numpy=1:2.3.5+ds-3ubuntu1 \
    && sed -i 's/^lite-nas:/moments-model:/' /etc/passwd /etc/group \
    && python3 -m venv --system-site-packages /opt/lite-nas-models \
    && /opt/lite-nas-models/bin/pip install --no-cache-dir --disable-pip-version-check -r /tmp/requirements.txt \
    && rm /tmp/requirements.txt \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && /opt/lite-nas-models/bin/pip --version \
    && /opt/lite-nas-models/bin/python -c 'import huggingface_hub, nats, numpy, onnxruntime, transformers'

USER 10001:10001
