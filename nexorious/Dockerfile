ARG BUILD_FROM
FROM ${BUILD_FROM}

ARG BUILD_ARCH
ARG BUILD_VERSION=0.102.0-ha09
ARG NEXORIOUS_UPSTREAM_VERSION=0.102.0

USER root

RUN apk add --no-cache bash jq postgresql18 postgresql18-contrib su-exec openssl \
    && mkdir -p /data/postgres /data/runtime /data/storage/backups \
    && chown -R postgres:postgres /data/postgres \
    && chown -R nexorious:nexorious /data/runtime /data/storage

COPY run.sh /run.sh
RUN chmod 0755 /run.sh

ENV PORT=8000 \
    STORAGE_PATH=/data/storage \
    BACKUP_PATH=/share/nexorious-backups \
    LEGENDARY_WORK_DIR=/data/runtime/legendary \
    LOG_LEVEL=info \
    HA_ADDON_VERSION=${BUILD_VERSION} \
    NEXORIOUS_UPSTREAM_VERSION=${NEXORIOUS_UPSTREAM_VERSION}

LABEL io.hass.version="${BUILD_VERSION}" \
      io.hass.type="app" \
      io.hass.arch="${BUILD_ARCH}" \
      org.opencontainers.image.title="Nexorious Home Assistant" \
      org.opencontainers.image.version="${BUILD_VERSION}" \
      org.opencontainers.image.description="Nexorious with bundled PostgreSQL"

EXPOSE 8000

ENTRYPOINT ["/run.sh"]
