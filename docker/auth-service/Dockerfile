FROM lite-nas/lite-nas-base:1.0.0

LABEL org.lite-nas.origin="lite-nas"

USER 0:0
# The host supplies PAM policy and account files; modules remain in the image.
RUN apt-get update && apt-get install --no-install-recommends -y \
    libpam-modules=1.7.0-5ubuntu3.2 libpam-pwquality=1.4.5-5build1 libpwquality1=1.4.5-5build1 \
    && sed -i 's/^lite-nas:/lite-nas-auth-service:/' /etc/passwd /etc/group \
    && rm -rf /var/lib/apt/lists/*

COPY auth-service /usr/libexec/lite-nas/auth-service

USER lite-nas-auth-service:lite-nas-auth-service
ENTRYPOINT ["/usr/libexec/lite-nas/auth-service"]
