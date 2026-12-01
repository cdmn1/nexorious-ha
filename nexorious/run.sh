#!/usr/bin/env bash
set -Eeuo pipefail

DATA_DIR=/data
PGDATA="$DATA_DIR/postgres"
RUNTIME_DIR="$DATA_DIR/runtime"
PASSWORD_FILE="$RUNTIME_DIR/postgres-password"
KEY_FILE="$RUNTIME_DIR/db-encryption-key"
PGLOG="$PGDATA/postgres.log"
PGPORT=5432
APP_PID=""

log() {
  printf '%s [nexorious-ha] %s\n' "$(date '+%Y/%m/%d %H:%M:%S')" "$*"
}

stop_services() {
  log "Stopping services..."
  if [[ -n "$APP_PID" ]] && kill -0 "$APP_PID" 2>/dev/null; then
    kill -TERM "$APP_PID" 2>/dev/null || true
    wait "$APP_PID" 2>/dev/null || true
  fi
  su-exec postgres pg_ctl -D "$PGDATA" -m fast -w stop >/dev/null 2>&1 || true
}
trap stop_services EXIT TERM INT

log " _   _ _______  __  __  ____  _____  _____  _____  _   _  _____"
log "| \\ | | ____\\ \\/ / |  _ \\/ ___|/ _ \\ / _ \\| | | |/ ____|"
log "|  \\| |  _|  \\  /  | |_) \\___ \\ | | | | | | | | | | (___"
log "| |\\  | |___ /  \\  |  _ < ___) | |_| | |_| | |_| |\\___ \\"
log "|_| \\_|_____/_/\\_\\ |_| \\_\\____/ \\___/ \\___/ \\___/|_____|"
log "NEXORIOUS-HA version ${HA_ADDON_VERSION:-unknown} (upstream ${NEXORIOUS_UPSTREAM_VERSION:-unknown})"
log "Starting Home Assistant add-on..."

mkdir -p /run/postgresql
chown postgres:postgres /run/postgresql
chmod 2775 /run/postgresql
# Home Assistant writes configured add-on options to /data/options.json.
# Keep the default when the option is absent, null, or empty, and trim
# accidental surrounding whitespace before validating the path.
BACKUP_PATH="/share/nexorious-backups"
if [[ -f /data/options.json ]]; then
  CONFIGURED_BACKUP_PATH="$(jq -r '.backup_path // empty' /data/options.json)"
  if [[ -n "$CONFIGURED_BACKUP_PATH" ]]; then
    BACKUP_PATH="$CONFIGURED_BACKUP_PATH"
  fi
  IGDB_CLIENT_ID="$(jq -r '.igdb_client_id // ""' /data/options.json)"
  IGDB_CLIENT_SECRET="$(jq -r '.igdb_client_secret // ""' /data/options.json)"
  THEGAMESDB_API_KEY="$(jq -r '.thegamesdb_api_key // ""' /data/options.json)"
  MOBYGAMES_API_KEY="$(jq -r '.mobygames_api_key // ""' /data/options.json)"
  PRICECHARTING_API_KEY="$(jq -r '.pricecharting_api_key // ""' /data/options.json)"
  LOG_LEVEL="$(jq -r '.log_level // "info"' /data/options.json)"
  MCP_ENABLED="$(jq -r '.mcp_enabled // true' /data/options.json)"
  UPDATE_CHECK_ENABLED="$(jq -r '.update_check_enabled // true' /data/options.json)"
  export IGDB_CLIENT_ID IGDB_CLIENT_SECRET THEGAMESDB_API_KEY MOBYGAMES_API_KEY PRICECHARTING_API_KEY LOG_LEVEL MCP_ENABLED UPDATE_CHECK_ENABLED
else
  log "WARNING: /data/options.json is missing; using default backup path."
fi
# Strip surrounding whitespace/newlines but preserve spaces inside directory names.
BACKUP_PATH="${BACKUP_PATH#"${BACKUP_PATH%%[![:space:]]*}"}"
BACKUP_PATH="${BACKUP_PATH%"${BACKUP_PATH##*[![:space:]]}"}"
log "Configured backup_path resolves to: [${BACKUP_PATH}]"
case "$BACKUP_PATH" in
  /share/*) ;;
  *) log "ERROR: backup_path must be inside the Home Assistant /share mount; resolved value was: [${BACKUP_PATH}]."; exit 1 ;;
esac
if [[ "$BACKUP_PATH" == *"/../"* || "$BACKUP_PATH" == */.. || "$BACKUP_PATH" == *"/./" ]]; then
  log "ERROR: backup_path must not contain dot-directory components."
  exit 1
fi
if [[ ! -d /share ]]; then
  log "ERROR: the Home Assistant /share mount is not available inside this add-on."
  exit 1
fi
mkdir -p "$PGDATA" "$RUNTIME_DIR" /data/storage/backups "$BACKUP_PATH" "$LEGENDARY_WORK_DIR"
chown -R postgres:postgres "$PGDATA"
chown -R nexorious:nexorious "$RUNTIME_DIR" /data/storage "$LEGENDARY_WORK_DIR"
chown nexorious:nexorious "$BACKUP_PATH"

# Preserve backups made by earlier add-on versions while moving the active
# backup location to the configured Home Assistant share directory.
while IFS= read -r -d '' old_backup; do
  target="$BACKUP_PATH/$(basename "$old_backup")"
  if [[ ! -e "$target" ]]; then
    cp "$old_backup" "$target"
    chown nexorious:nexorious "$target"
    log "Copied existing backup into configured directory: $(basename "$old_backup")"
  fi
done < <(find /data/storage/backups -maxdepth 1 -type f -name 'nexorious-backup-*.tar.gz' -print0)

if [[ ! -s "$PASSWORD_FILE" ]]; then
  openssl rand -hex 32 > "$PASSWORD_FILE"
  chmod 0600 "$PASSWORD_FILE"
fi
if [[ ! -s "$KEY_FILE" ]]; then
  openssl rand -base64 32 > "$KEY_FILE"
  chmod 0600 "$KEY_FILE"
fi
POSTGRES_PASSWORD="$(cat "$PASSWORD_FILE")"
DB_ENCRYPTION_KEY="$(cat "$KEY_FILE")"
export DB_ENCRYPTION_KEY

if [[ ! -s "$PGDATA/PG_VERSION" ]]; then
  log "Initializing bundled PostgreSQL 18 database..."
  su-exec postgres initdb -D "$PGDATA" --encoding=UTF8 --locale=C
  {
    echo "listen_addresses = '127.0.0.1'"
    echo "port = $PGPORT"
    echo "password_encryption = 'scram-sha-256'"
  } >> "$PGDATA/postgresql.conf"
  cat >> "$PGDATA/pg_hba.conf" <<'EOF'
host all all 127.0.0.1/32 scram-sha-256
EOF
fi

log "Starting bundled PostgreSQL..."
if ! su-exec postgres pg_ctl -D "$PGDATA" -l "$PGLOG" -w start; then
  log "ERROR: PostgreSQL did not start; printing its log for diagnosis."
  if [[ -f "$PGLOG" ]]; then
    tail -n 100 "$PGLOG" || true
  else
    log "PostgreSQL log file was not created: $PGLOG"
    ls -ld "$PGDATA" || true
    ls -la "$PGDATA" || true
  fi
  exit 1
fi

su-exec postgres psql -d postgres -v ON_ERROR_STOP=1 \
  -c "ALTER ROLE postgres WITH PASSWORD '$POSTGRES_PASSWORD';"
if ! su-exec postgres psql -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = 'nexorious'" | grep -q 1; then
  log "Creating Nexorious database..."
  su-exec postgres createdb -O postgres nexorious
fi

log "Preparing Nexorious database role..."
export POSTGRES_PASSWORD
export DB_ADMIN_USER=postgres
export DB_ADMIN_PASSWORD="$POSTGRES_PASSWORD"
export DATABASE_URL="postgres://nexorious_app:$POSTGRES_PASSWORD@127.0.0.1:$PGPORT/nexorious?sslmode=disable"
if ! su-exec nexorious /app/nexorious ensure-db-role; then
  log "ERROR: ensure-db-role failed; refusing to start the application."
  exit 1
fi

export PORT=8000
# The Home Assistant direct web UI uses plain HTTP on the local network.
export SESSION_COOKIE_SECURE=false
export STORAGE_PATH=/data/storage
export BACKUP_PATH
export LOG_LEVEL="${LOG_LEVEL:-info}"
export MCP_ENABLED="${MCP_ENABLED:-true}"
export UPDATE_CHECK_ENABLED="${UPDATE_CHECK_ENABLED:-true}"
export IGDB_CLIENT_ID="${IGDB_CLIENT_ID:-}"
export IGDB_CLIENT_SECRET="${IGDB_CLIENT_SECRET:-}"
export THEGAMESDB_API_KEY="${THEGAMESDB_API_KEY:-}"
export MOBYGAMES_API_KEY="${MOBYGAMES_API_KEY:-}"
export PRICECHARTING_API_KEY="${PRICECHARTING_API_KEY:-}"

log "Nexorious backups will be stored in: $BACKUP_PATH"
log "Starting Nexorious ${NEXORIOUS_UPSTREAM_VERSION} (HA build ${HA_ADDON_VERSION})..."
log "Database is local and persistent; application migrations are applied at startup."
su-exec nexorious /app/nexorious serve --migrate &
APP_PID=$!
wait "$APP_PID"
