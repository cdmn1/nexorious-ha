# Changelog

## 0.102.0-ha19

- Fix TheGamesDB v1.1 search response decoding: the API returns games as an array with numeric `id` fields, not an object keyed by game ID.
- Detect provider-level API errors and include TheGamesDB front-cover artwork when supplied.


## 0.102.0-ha18

- Add public PriceCharting catalogue search for non-price metadata without requiring an account or API key.
- Preserve catalogue provider identity and PAL/Japan physical-release records; link the selected edition to each collection entry and show it on the game detail page.
- Backfill existing games as IGDB sources and reserve positive internal IDs for non-IGDB catalogue records.
- Add source attribution and keep PriceCharting valuation fields out of Nexorious.


## 0.102.0-ha17

- Route selected non-IGDB catalogue records through the new import endpoint while retaining the existing IGDB confirmation flow.


## 0.102.0-ha16

- Add a source selector and cross-catalogue search results to the Add Game page; correct the page JSX.


## 0.102.0-ha15

- Tighten catalogue import transaction error handling and migration sequence casting.


## 0.102.0-ha14

- Add a catalogue import endpoint that stores provider identity and candidate release records without changing legacy IGDB IDs.


## 0.102.0-ha13

- Correct the provider router patch hunk and enforce a one-request-per-second minimum interval per catalogue provider.


## 0.102.0-ha12

- Add provider discovery and search endpoints for TheGamesDB, MobyGames, and PriceCharting.
- Add source identity and regional release database tables while preserving existing IGDB IDs.


## 0.102.0-ha11

- Add optional Home Assistant configuration fields for TheGamesDB, MobyGames, and PriceCharting API credentials.
- Pass catalogue provider credentials securely to the application environment; no database or backup paths are changed.


## 0.102.0-ha10

- Start the multi-catalogue development branch.
- Build the Nexorious frontend and Go application from a pinned upstream source commit while retaining the official runtime image and Home Assistant PostgreSQL/persistence setup.
- Add a dedicated integration design covering provider identities, regional releases, provider credentials, and data-retention constraints.

## 0.102.0-ha09

- Make backup path option loading resilient to absent, empty, or whitespace-padded values.
- Log the resolved path before validation and distinguish invalid paths from an unavailable `/share` mount.

## 0.102.0-ha08

- Restore the standard Nexorious web interface; remove the separate backup directory-listing server and its Ingress panel.
- Add a configurable `backup_path` option, defaulting to `/share/nexorious-backups`, and mount Home Assistant's `/share` directory read-write.
- Pass the selected path to Nexorious through its native `BACKUP_PATH` setting so the built-in admin backup page continues to manage backups.
- Copy existing archives from the previous internal backup directory into the new location without deleting the originals.
- Restrict the configured backup path to directories under `/share`.

## 0.102.0-ha07

- Add a read-only backup browser in the Home Assistant sidebar, protected by Home Assistant Ingress authentication.
- Allow browsing backup folders and downloading backup files without exposing a separate unauthenticated network port.
- Keep the existing Nexorious web interface on its current direct HTTP address.

## 0.102.0-ha06

- Replace Ingress with direct HTTP access because the upstream Nexorious frontend uses root-relative routes and assets that do not support Home Assistant's changing Ingress path.
- Publish container port 8000 on host port 8000 and add the Home Assistant Open Web UI link.
- Disable Secure cookies for the local HTTP endpoint so browser sessions work over the default Home Assistant LAN URL.

## 0.102.0-ha05

- Create and set ownership of `/run/postgresql` before starting PostgreSQL, fixing missing socket lock directory on startup.

## 0.102.0-ha04

- Show a prominent NEXORIOUS-HA ASCII startup banner with the HA build and upstream version.

## 0.102.0-ha03

- Print the PostgreSQL startup log in Home Assistant logs if the database fails to start.

## 0.102.0-ha02

- Fix PostgreSQL log file placement so the postgres service can create it.
- Restore repository metadata and add-on packaging assets.

## 0.102.0-ha01

- Initial Home Assistant add-on packaging.
- Bundle PostgreSQL 18 in the add-on container.
- Add Home Assistant Ingress and optional direct HTTP access.
- Persist database, generated secrets, uploads, and backups under `/data`.
- Run upstream database-role setup and migrations at startup.
