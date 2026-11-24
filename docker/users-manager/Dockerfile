FROM lite-nas/lite-nas-base:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
# Host /etc supplies policy and account files; PAM binaries and modules live in the image.
RUN timeout -k 10s 900s apt-get update && timeout -k 10s 900s apt-get install --no-install-recommends -y \
    passwd=1:4.17.4-2ubuntu3 libpam-modules=1.7.0-5ubuntu3.2 \
    libpam-pwquality=1.4.5-5build1 libpwquality1=1.4.5-5build1 \
    && sed -i 's/^lite-nas:/lite-nas-users-manager:/' /etc/passwd /etc/group \
    && rm -rf /var/lib/apt/lists/*

COPY users-manager /usr/libexec/lite-nas/users-manager

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/users-manager"]
