FROM lite-nas/lite-nas-base:1.0.0

LABEL org.opencontainers.image.title="LiteNAS PostgreSQL 18" \
    org.lite-nas.origin="lite-nas"

ARG DEBIAN_FRONTEND=noninteractive
ARG POSTGRESQL_COMMON_VERSION=297.pgdg26.04+1
ARG POSTGRESQL_VERSION=18.7-1.pgdg26.04+5
USER 0:0
ENV PGDATA=/var/lib/postgresql/18/docker \
    PATH=/usr/lib/postgresql/18/bin:$PATH

# Retain the official image's database owner and suppress distro cluster creation.
RUN groupadd --gid 999 postgres \
    && useradd --system --uid 999 --gid postgres --home-dir /var/lib/postgresql --no-create-home --shell /usr/sbin/nologin postgres \
    && printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d \
    && chmod 0755 /usr/sbin/policy-rc.d \
    && timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install -y --no-install-recommends curl \
    && curl --retry 5 --connect-timeout 30 --max-time 60 --fail --silent --show-error --location https://www.postgresql.org/media/keys/ACCC4CF8.asc \
        --output /usr/share/keyrings/postgresql-pgdg.asc \
    && printf '%s\n' \
        'deb [signed-by=/usr/share/keyrings/postgresql-pgdg.asc] https://apt.postgresql.org/pub/repos/apt resolute-pgdg main' \
        > /etc/apt/sources.list.d/postgresql-pgdg.list \
    && timeout -k 10s 900s apt-get update \
    && timeout -k 10s 900s apt-get install -y --no-install-recommends "postgresql-common=${POSTGRESQL_COMMON_VERSION}" \
    && install -d -m 0755 /etc/postgresql-common/createcluster.d \
    && printf 'create_main_cluster = false\n' > /etc/postgresql-common/createcluster.d/99-litenas.conf \
    && timeout -k 10s 900s apt-get install -y --no-install-recommends "postgresql-18=${POSTGRESQL_VERSION}" \
    && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' postgresql-18)" ge 18.7 \
    && apt-get purge -y curl \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* /usr/sbin/policy-rc.d \
    && install -d -m 0755 /etc/postgresql-custom /run/postgresql

USER 999:999
ENTRYPOINT ["/usr/lib/postgresql/18/bin/postgres"]
