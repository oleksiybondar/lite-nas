FROM lite-nas/moments-models-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments captions" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

ENV LITE_NAS_CAPTION_MODEL_DIR=/usr/local/lib/lite-nas/moments/smolvlm-model

USER 0:0
# hadolint ignore=DL3008
RUN timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install --no-install-recommends -y python3-pil \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && /opt/lite-nas-models/bin/python -c 'import PIL, onnxruntime, transformers'

COPY caption_image.py install_caption_model.py model_nats_service.py model_runtime.py ai_input.py /opt/lite-nas/

RUN sed -i 's/^moments-model:/lite-nas-moments-captions:/' /etc/passwd /etc/group

USER 10001:10001
WORKDIR /opt/lite-nas
ENTRYPOINT ["/opt/lite-nas-models/bin/python", "/opt/lite-nas/model_nats_service.py"]
