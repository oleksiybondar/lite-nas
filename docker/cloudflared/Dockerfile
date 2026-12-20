FROM lite-nas/lite-nas-base:1.0.0
USER 0:0
COPY install-image.sh /tmp/install-lite-nas-image.sh
RUN /bin/bash /tmp/install-lite-nas-image.sh cloudflared
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/cloudflared"]
