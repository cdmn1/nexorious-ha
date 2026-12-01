# Multi-catalogue game lookup design

This document tracks the Nexorious HA multi-catalogue extension. It applies only to
`cdmn1/nexorious-ha`; upstream `drzero42/nexorious` is not modified.

## User requirements

- The collection is mostly retro games, especially PAL and Japanese releases.
- When adding a game, the user must choose the metadata database to search:
  IGDB, TheGamesDB, MobyGames, or PriceCharting.
- Existing IGDB lookup remains available.
- Provider-specific IDs and release/region identity must not be conflated.
- Existing PostgreSQL data, encryption key, storage, and backups must survive upgrades.

## Architecture

### Separate game identity from release identity

The current Nexorious model is IGDB-centric: `games.id` is populated from an
IGDB ID, and the add flow fetches full IGDB metadata before inserting that row.
Simply mapping other providers' IDs into this column would cause collisions and
would incorrectly merge regional editions.

The extension therefore needs a provider-neutral catalogue identity and a
release/edition record. A provider result is first retained as a source record
(`provider`, `provider_game_id`, source URL, raw/normalized metadata); a
platform release is a separate record with region/country, release date,
product code/UPC when available, and artwork. PAL and Japan releases must be
selectable independently. Existing games are backfilled as IGDB-linked
catalogue records without changing their current IDs or user-library links.

### Provider adapter contract

Each provider adapter exposes:
- availability/configuration status;
- title search;
- full-detail fetch for a selected provider result;
- normalized title, synopsis, developer, publisher, platform, date, artwork,
  source URL and provider ID;
- zero or more release candidates, with region/country and product code where
  the provider supplies them.

The API returns one common result envelope with an explicit provider ID.
Import requests include both provider name and provider ID; they never accept
an arbitrary numeric ID without its provider namespace.

### Add-game user experience

The add page offers a provider selector (IGDB, TheGamesDB, MobyGames,
PriceCharting). Search results identify their source and show platform and
release-region hints when available. Selecting a result leads to a release
selection step when multiple regional/platform editions exist. The selected
release is saved with the catalogue game and the user can then add their owned
copy to the library.

### Provider-specific notes

- **IGDB:** retain the existing integration and compatibility path.
- **TheGamesDB:** use its v1.1 name-search endpoint with platform, region and
  country filters; fetch details and box art using its documented endpoints.
- **MobyGames:** new integrations use API v2. Fetch platform/release details
  separately from the base game result; respect subscription request limits.
- **PriceCharting:** API access requires a paid subscription and is limited to
  one request per second. The API/CSV data is licensed for internal use only,
  must not be exposed to third parties without a commercial agreement, and
  gathered data must be purged after the subscription ends. Keep this provider
  optional, do not make it a dependency for basic catalogue use, and do not
  present PriceCharting values as public/shared metadata.

## Implementation sequence

1. Build the HA image from a pinned Nexorious source release while preserving
   the existing HA runtime, PostgreSQL service, startup script, and persistent
   paths. Add source patches only in this fork.
2. Add provider configuration and server-side adapter interfaces.
3. Add provider-neutral catalogue source and release schema migrations. Ensure
   upgrades are additive and existing IGDB IDs/library links remain valid.
4. Implement TheGamesDB, MobyGames and PriceCharting adapters with tests and
   rate limiting.
5. Add provider selection, common result rendering, and release selection to
   the add-game flow.
6. Verify migration from an existing database, manual game creation, PAL/JPN
   edition separation, and backup/restore before publishing a test image.

## Safety and compatibility

- Never drop, recreate, or reinitialize the existing database.
- Do not overwrite or regenerate the existing encryption key.
- Preserve `/data`, `/share/nexorious-backups`, and the current HA port setup.
- Pin the upstream source version; do not silently build from upstream main.
- Do not prompt the user to install until the final amd64 image and manifest
  builds both pass.
