FROM lite-nas/lite-nas-base:1.0.0
USER 0:0
COPY install-image.sh /tmp/install-lite-nas-image.sh
COPY tailscale/image/ /tmp/litenas-image/
RUN /bin/bash /tmp/install-lite-nas-image.sh tailscale
USER 10001:10001
ENTRYPOINT ["/usr/local/sbin/entrypoint.sh"]
