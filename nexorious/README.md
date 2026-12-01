# Nexorious Home Assistant Add-on

A Home Assistant add-on packaging [Nexorious](https://github.com/drzero42/nexorious) with its own bundled PostgreSQL 18 database.

## Current build

- Upstream Nexorious: **0.102.0**
- HA iteration: **ha01**
- Add-on version: **0.102.0-ha01**

The version format is `<upstream-version>-haNN`. Increment `haNN` for Home Assistant packaging changes that retain the same upstream release. When upstream changes, use the new upstream version and reset the HA iteration to `ha01`.

## Features

- Bundled PostgreSQL 18; no external database service is required.
- Home Assistant Ingress for browser access from the sidebar.
- Optional direct HTTP port mapping on port 8000.
- Persistent database, uploaded files, backups, generated database password, and encryption key under `/data`.
- Automatic database-role preparation and schema migrations at startup.
- IGDB credentials are optional at install time; configure them to enable game search and metadata imports.
- The upstream Nexorious binary includes its web frontend. Storefront integrations shipped in the official upstream image are retained.

## Installation

1. In Home Assistant, open **Settings → Apps → Install app**.
2. Open the menu and choose **Repositories**.
3. Add `https://github.com/cdmn1/nexorious-ha`.
4. Find **Nexorious** in the repository section, install it, and start it.
5. Open it from the Home Assistant sidebar.

## Configuration

- `igdb_client_id` and `igdb_client_secret`: IGDB API credentials. Nexorious can start without them, but game search and metadata import require them.
- `log_level`: `debug`, `info`, `warn`, or `error`.
- `mcp_enabled`: Enable or disable the Nexorious MCP endpoint.
- `update_check_enabled`: Allow Nexorious to check for upstream releases.

The PostgreSQL password and `DB_ENCRYPTION_KEY` are generated automatically on first start and persisted in the add-on data directory. Do not delete the add-on data directory if you want to retain the database and encrypted credentials.

## Data and backups

All persistent state lives under the Home Assistant add-on `/data` mount. Nexorious uploads and its own backups are stored under `/data/storage`; PostgreSQL data is stored under `/data/postgres`.

**Important:** take and retain independent backups before upgrading. Nexorious is still in beta and its upstream project documents breaking migration boundaries before 1.0. The add-on does not change or bypass those upstream upgrade requirements.

## Versioning

Use `<upstream-version>-haNN`, for example `0.102.0-ha01`, `0.102.0-ha02`, then `0.103.0-ha01` when the upstream release advances. Keep the upstream version in `build.yaml` synchronized with the upstream image tag.

## Architecture

Initial builds target `amd64` and `aarch64`, matching the official upstream container image.
