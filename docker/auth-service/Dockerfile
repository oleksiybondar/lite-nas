FROM lite-nas/lite-nas-base:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
# The host supplies PAM policy and account files; modules remain in the image.
RUN timeout -k 10s 900s apt-get update && timeout -k 10s 900s apt-get install --no-install-recommends -y \
    libpam-google-authenticator libpam-modules=1.7.0-5ubuntu3.2 libpam-pwquality=1.4.5-5build1 libpwquality1=1.4.5-5build1 \
    && sed -i 's/^lite-nas:/lite-nas-auth-service:/' /etc/passwd /etc/group \
    && rm -rf /var/lib/apt/lists/*

COPY auth-service /usr/libexec/lite-nas/auth-service

USER 10001:10001
ENTRYPOINT ["/usr/libexec/lite-nas/auth-service"]
