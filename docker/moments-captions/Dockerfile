FROM lite-nas/moments-models-pytorch:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments captions" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

ENV LITE_NAS_BLIP_MODEL_DIR=/usr/local/lib/lite-nas/moments/blip-model

USER 0:0
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install --no-install-recommends -y python3-pil \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && /opt/lite-nas-models/bin/python -c 'import PIL, torch, transformers'

COPY caption_image.py install_caption_model.py model_nats_service.py /opt/lite-nas/

RUN sed -i 's/^moments-model:/lite-nas-moments-captions:/' /etc/passwd /etc/group

USER lite-nas-moments-captions:lite-nas-moments-captions
WORKDIR /opt/lite-nas
ENTRYPOINT ["/opt/lite-nas-models/bin/python", "/opt/lite-nas/model_nats_service.py"]
