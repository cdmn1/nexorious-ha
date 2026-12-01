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
BACKUP_SERVER_PID=""

log() {
  printf '%s [nexorious-ha] %s\\n' "$(date '+%Y/%m/%d %H:%M:%S')" "$*"
}

stop_services() {
  log "Stopping services..."
  if [[ -n "$APP_PID" ]] && kill -0 "$APP_PID" 2>/dev/null; then
    kill -TERM "$APP_PID" 2>/dev/null || true
    wait "$APP_PID" 2>/dev/null || true
  fi
  if [[ -n "$BACKUP_SERVER_PID" ]] && kill -0 "$BACKUP_SERVER_PID" 2>/dev/null; then
    kill -TERM "$BACKUP_SERVER_PID" 2>/dev/null || true
    wait "$BACKUP_SERVER_PID" 2>/dev/null || true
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

mkdir -p "$PGDATA" "$RUNTIME_DIR" /data/storage/backups "$LEGENDARY_WORK_DIR"
mkdir -p /run/postgresql
chown postgres:postgres /run/postgresql
chmod 2775 /run/postgresql
if [[ -f /data/options.json ]]; then
  IGDB_CLIENT_ID="$(jq -r '.igdb_client_id // ""' /data/options.json)"
  IGDB_CLIENT_SECRET="$(jq -r '.igdb_client_secret // ""' /data/options.json)"
  LOG_LEVEL="$(jq -r '.log_level // "info"' /data/options.json)"
  MCP_ENABLED="$(jq -r '.mcp_enabled // true' /data/options.json)"
  UPDATE_CHECK_ENABLED="$(jq -r '.update_check_enabled // true' /data/options.json)"
  export IGDB_CLIENT_ID IGDB_CLIENT_SECRET LOG_LEVEL MCP_ENABLED UPDATE_CHECK_ENABLED
fi
chown -R postgres:postgres "$PGDATA"
chown -R nexorious:nexorious "$RUNTIME_DIR" /data/storage "$LEGENDARY_WORK_DIR"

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

su-exec postgres psql -d postgres -v ON_ERROR_STOP=1 \\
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
export BACKUP_PATH=/data/storage/backups
export LOG_LEVEL="${LOG_LEVEL:-info}"
export MCP_ENABLED="${MCP_ENABLED:-true}"
export UPDATE_CHECK_ENABLED="${UPDATE_CHECK_ENABLED:-true}"
export IGDB_CLIENT_ID="${IGDB_CLIENT_ID:-}"
export IGDB_CLIENT_SECRET="${IGDB_CLIENT_SECRET:-}"

log "Starting Home Assistant backup browser on the authenticated Ingress panel..."
python3 /backup_server.py &
BACKUP_SERVER_PID=$!

log "Starting Nexorious ${NEXORIOUS_UPSTREAM_VERSION} (HA build ${HA_ADDON_VERSION})..."
log "Database is local and persistent; application migrations are applied at startup."
su-exec nexorious /app/nexorious serve --migrate &
APP_PID=$!
wait "$APP_PID"
