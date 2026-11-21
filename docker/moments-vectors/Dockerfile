FROM lite-nas/moments-models-base:1.0.0

ARG LITE_NAS_IMAGE_VERSION=unknown
LABEL org.opencontainers.image.title="LiteNAS Moments vectors" \
    org.opencontainers.image.version="$LITE_NAS_IMAGE_VERSION" \
    org.lite-nas.origin="lite-nas"

COPY embed_text.py install_embedding_model.py install_e5_model.py model_nats_service.py smoke_embedding_model.py upgrade_embedding_model.py /opt/lite-nas/

USER 0:0
RUN sed -i 's/^moments-model:/lite-nas-moments-vectors:/' /etc/passwd /etc/group

USER lite-nas-moments-vectors:lite-nas-moments-vectors
WORKDIR /opt/lite-nas
ENTRYPOINT ["/opt/lite-nas-models/bin/python", "/opt/lite-nas/model_nats_service.py"]
