FROM lite-nas/moments-models-pytorch:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments translations" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

USER 0:0
RUN /opt/lite-nas-models/bin/pip install --no-cache-dir --disable-pip-version-check langid==1.1.6 sentencepiece==0.2.1 sacremoses==0.1.1 \
    && /opt/lite-nas-models/bin/python -c 'import langid, sacremoses, sentencepiece, torch, transformers'

COPY translate_text.py translate_nats_service.py install_translation_models.py model_nats_service.py /opt/lite-nas/

RUN sed -i 's/^moments-model:/lite-nas-moments-translate:/' /etc/passwd /etc/group

USER lite-nas-moments-translate:lite-nas-moments-translate
WORKDIR /opt/lite-nas
ENTRYPOINT ["/opt/lite-nas-models/bin/python", "/opt/lite-nas/translate_nats_service.py"]
