FROM lite-nas/moments-models-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments translations" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

ENV MALLOC_ARENA_MAX=1 \
    USE_TORCH=0

USER 0:0
RUN /opt/lite-nas-models/bin/pip install --no-cache-dir --disable-pip-version-check langid==1.1.6 sentencepiece==0.2.1 sacremoses==0.1.1 \
    && /opt/lite-nas-models/bin/python -c 'import langid, sacremoses, sentencepiece, onnxruntime, transformers'

COPY translate_text.py translate_nats_service.py install_translation_models.py model_nats_service.py model_runtime.py ai_input.py /opt/lite-nas/

RUN sed -i 's/^moments-model:/lite-nas-moments-translate:/' /etc/passwd /etc/group

USER 10001:10001
WORKDIR /opt/lite-nas
ENTRYPOINT ["/opt/lite-nas-models/bin/python", "/opt/lite-nas/translate_nats_service.py"]
