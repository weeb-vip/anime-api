-- The read-store half of the scraper's CharacterIdentityAndTitleLinks
-- migration (anime_scraper PR #32): one character row shared by every anime
-- and work it appears in, and a link per appearance carrying the role there.
--
--   anime_character.mal_character_id   MAL's character id -- the identity.
--   anime_character_anime_link         anime <-> character, with the role
--   work_character_link                work  <-> character, with the role
--
-- character-staff-sync copies these here under the same names.
--
-- Types follow this store's conventions rather than the scraper's exactly:
-- ids are varchar(36), not uuid or unbounded varchar, for the reason 000062
-- and 000063 give -- every id column here is varchar(36) so joins between them
-- need no cast and can use their indexes. Names and roles are unbounded
-- varchar, as in the scraper, so no scraped value is ever too long to sync.
--
-- What is deliberately not mirrored:
--
--   * The scraper's unique indexes on mal_character_id and on
--     (anime_id, character_id) / (work_id, character_id). The scraper enforces
--     them where the data is written; here a unique constraint would only turn
--     CDC events arriving out of order (a link repointed from a per-anime row
--     to the shared one is a delete and an insert) into rejected rows. Nothing
--     here looks a character up by mal_character_id yet, so it gets no index
--     at all -- 000054-000061 exist because unused indexes cost writes.
--
--   * anime_character.anime_id stays NOT NULL. character-staff-sync writes a
--     null from the scraper as '', which no anime-scoped query matches.
--
--   * The scraper's backfill of one anime link per existing character. Its
--     inserts reach this store through CDC like any other row; inserting them
--     here too would give each link two ids.
--
-- No foreign keys, as with work: CDC makes no ordering promise across tables.

ALTER TABLE "anime_character" ADD COLUMN IF NOT EXISTS "mal_character_id" integer;

CREATE TABLE IF NOT EXISTS "anime_character_anime_link" (
    "id"             varchar(36) NOT NULL,
    "anime_id"       varchar(36) NOT NULL,
    "character_id"   varchar(36) NOT NULL,
    "character_name" varchar NOT NULL,
    "role"           varchar NOT NULL,
    "created_at"     timestamptz NOT NULL DEFAULT now(),
    "updated_at"     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT "anime_character_anime_link_pkey" PRIMARY KEY ("id")
);

-- An anime's cast page reads by anime_id; a voice actor's credits reach a
-- character's anime by character_id.
CREATE INDEX IF NOT EXISTS "idx_anime_character_anime_link_anime_id"
    ON "anime_character_anime_link" ("anime_id");
CREATE INDEX IF NOT EXISTS "idx_anime_character_anime_link_character_id"
    ON "anime_character_anime_link" ("character_id");

CREATE TRIGGER anime_character_anime_link_set_updated_at BEFORE UPDATE ON "anime_character_anime_link"
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS "work_character_link" (
    "id"             varchar(36) NOT NULL,
    "work_id"        varchar(36) NOT NULL,
    "character_id"   varchar(36) NOT NULL,
    "character_name" varchar NOT NULL,
    "role"           varchar NOT NULL,
    "created_at"     timestamptz NOT NULL DEFAULT now(),
    "updated_at"     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT "work_character_link_pkey" PRIMARY KEY ("id")
);

CREATE INDEX IF NOT EXISTS "idx_work_character_link_work_id"
    ON "work_character_link" ("work_id");
CREATE INDEX IF NOT EXISTS "idx_work_character_link_character_id"
    ON "work_character_link" ("character_id");

CREATE TRIGGER work_character_link_set_updated_at BEFORE UPDATE ON "work_character_link"
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
