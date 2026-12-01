ARG BUILD_FROM
ARG NEXORIOUS_UPSTREAM_VERSION=0.102.0
ARG NEXORIOUS_UPSTREAM_COMMIT=3624ebc74ced2d8ee7507c14fea7db2082fd5144

# Build the exact upstream source revision so this fork can carry its own
# application-level changes without modifying the upstream repository.
FROM alpine/git:2.47.2 AS upstream-source
ARG NEXORIOUS_UPSTREAM_COMMIT
WORKDIR /src
RUN git init . \
    && git remote add origin https://github.com/drzero42/nexorious.git \
    && git fetch --depth 1 origin ${NEXORIOUS_UPSTREAM_COMMIT} \
    && git checkout --detach FETCH_HEAD

COPY source-overlay/ /source-overlay/
COPY patches/multi-catalogue-router.patch /tmp/multi-catalogue-router.patch
RUN cp -a /source-overlay/. /src/ \
    && git apply /tmp/multi-catalogue-router.patch \
    && rm /tmp/multi-catalogue-router.patch

FROM docker.io/library/node:26-alpine AS frontend-build
WORKDIR /src
COPY --from=upstream-source /src/ui/frontend/package.json /src/ui/frontend/package-lock.json ./ui/frontend/
RUN cd ui/frontend && npm ci
COPY --from=upstream-source /src/ui/frontend ./ui/frontend
RUN cd ui/frontend && npm run build && touch dist/.gitkeep

FROM docker.io/library/golang:1.27-alpine AS go-build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY --from=upstream-source /src/go.mod /src/go.sum ./
RUN go mod download
COPY --from=upstream-source /src ./
COPY --from=frontend-build /src/ui/frontend/dist ./ui/frontend/dist
ARG NEXORIOUS_UPSTREAM_VERSION
ARG NEXORIOUS_UPSTREAM_COMMIT
RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath \
      -ldflags "-s -w -X main.version=${NEXORIOUS_UPSTREAM_VERSION} -X main.commit=${NEXORIOUS_UPSTREAM_COMMIT}" \
      -o /out/nexorious ./cmd/nexorious
RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath \
      -ldflags "-s -w -X main.version=${NEXORIOUS_UPSTREAM_VERSION} -X main.commit=${NEXORIOUS_UPSTREAM_COMMIT}" \
      -o /out/nexctl ./cmd/nexctl

# Keep the official upstream runtime image for all runtime dependencies and
# users. Only replace the application binaries with the fork's source build.
FROM ${BUILD_FROM}
ARG BUILD_ARCH
ARG BUILD_VERSION=0.102.0-ha19
ARG NEXORIOUS_UPSTREAM_VERSION=0.102.0
ARG NEXORIOUS_UPSTREAM_COMMIT=3624ebc74ced2d8ee7507c14fea7db2082fd5144

USER root
COPY --from=go-build --chown=nexorious:nexorious --chmod=0755 /out/nexorious /app/nexorious
COPY --from=go-build --chown=root:root --chmod=0755 /out/nexctl /usr/local/bin/nexctl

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
    NEXORIOUS_UPSTREAM_VERSION=${NEXORIOUS_UPSTREAM_VERSION} \
    NEXORIOUS_UPSTREAM_COMMIT=${NEXORIOUS_UPSTREAM_COMMIT}

LABEL io.hass.version="${BUILD_VERSION}" \
      io.hass.type="app" \
      io.hass.arch="${BUILD_ARCH}" \
      org.opencontainers.image.title="Nexorious Home Assistant" \
      org.opencontainers.image.version="${BUILD_VERSION}" \
      org.opencontainers.image.description="Nexorious with bundled PostgreSQL and fork-built application"

EXPOSE 8000

ENTRYPOINT ["/run.sh"]
