CREATE SEQUENCE IF NOT EXISTS games_catalogue_id_seq AS integer START WITH 2000000000 INCREMENT BY 1 MINVALUE 1 MAXVALUE 2147483647 NO CYCLE;
SELECT setval('games_catalogue_id_seq', GREATEST(2000000000, COALESCE((SELECT MAX(id) FROM games), 0) + 1), false);
CREATE TABLE IF NOT EXISTS game_catalogue_sources (
 id bigserial PRIMARY KEY,
 game_id integer NOT NULL REFERENCES games(id) ON DELETE CASCADE,
 provider text NOT NULL,
 external_id text NOT NULL,
 source_url text,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(provider, external_id),
 UNIQUE(game_id, provider)
);
INSERT INTO game_catalogue_sources (game_id, provider, external_id, source_url)
SELECT id, 'igdb', id::text,
       CASE WHEN NULLIF(igdb_slug, '') IS NOT NULL THEN 'https://www.igdb.com/games/' || igdb_slug ELSE NULL END
FROM games
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS game_releases (
 id bigserial PRIMARY KEY,
 game_id integer NOT NULL REFERENCES games(id) ON DELETE CASCADE,
 provider text NOT NULL,
 external_release_id text NOT NULL,
 platform text,
 region text,
 country text,
 release_date date,
 product_code text,
 barcode text,
 artwork_url text,
 label text,
 metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(game_id, provider, external_release_id)
);
CREATE INDEX IF NOT EXISTS idx_game_releases_game_id ON game_releases(game_id);
CREATE INDEX IF NOT EXISTS idx_game_releases_region ON game_releases(region);

CREATE TABLE IF NOT EXISTS user_game_releases (
 user_game_id text NOT NULL REFERENCES user_games(id) ON DELETE CASCADE,
 game_release_id bigint NOT NULL REFERENCES game_releases(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(user_game_id, game_release_id)
);
CREATE INDEX IF NOT EXISTS idx_user_game_releases_release_id ON user_game_releases(game_release_id);
