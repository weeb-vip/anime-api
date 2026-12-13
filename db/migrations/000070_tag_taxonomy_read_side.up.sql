-- The read-store half of the scraper's tag taxonomy (anime-scraper-go #3,
-- design "Multi-source catalog and tag normalisation"): canonical tags with a
-- slug and a category, and per-title tags carrying a score, a spoiler flag and
-- the sources that agree on them, for anime and works alike.
--
-- anime-sync copies the scraper's `tag` table into `tags` and its `media_tag`
-- table into `anime_tags` (media_kind 'anime') or `work_tags` (media_kind
-- 'work'). Until it is switched over (TAGS_SOURCE=media_tag) it also keeps
-- deriving anime_tags from anime.genres, so both kinds of row live here side
-- by side for a while:
--
--   tags.write_side_id NULL   a tag known only by name, created from
--                             anime.genres. Slug and category stay NULL.
--   anime_tags.sources NULL   a link derived from anime.genres. Links from
--                             media_tag always carry a (possibly empty) array,
--                             which is how the genres path knows which rows
--                             are its own to replace and which to leave alone.
--
-- When a scraper tag arrives whose name matches a slug-less row, anime-sync
-- adopts that row rather than creating a second one, so Anime.tags never lists
-- the same name twice.
--
-- Columns are additive and nullable or defaulted, so the running anime-api and
-- anime-sync carry on unchanged until they are upgraded. No foreign keys, as
-- with work and the character links: CDC makes no ordering promise across
-- tables.

-- ---------------------------------------------------------------- tags
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "slug" varchar(100);
-- genre | theme | demographic | setting | content | format, as the scraper's
-- tag_category_check allows. Not checked here: the scraper enforces it, and a
-- new category there should not need a migration here before it can sync.
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "category" varchar(20);
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "description" text;
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "is_adult" boolean NOT NULL DEFAULT false;
-- This table's own id of the parent tag (tags.id), resolved by anime-sync from
-- the scraper's parent_id. Not the scraper's id: everything here joins on
-- tags.id.
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "parent_id" bigint;
-- The scraper's tag.id. What anime-sync matches tag and media_tag events on;
-- NULL for name-only rows from anime.genres.
ALTER TABLE "tags" ADD COLUMN IF NOT EXISTS "write_side_id" bigint;

-- Unique indexes rather than constraints so IF NOT EXISTS keeps this
-- re-runnable. NULLs are distinct, so any number of legacy rows can lack both.
-- ON CONFLICT (write_side_id) infers the index all the same.
CREATE UNIQUE INDEX IF NOT EXISTS "tags_slug_key" ON "tags" ("slug");
CREATE UNIQUE INDEX IF NOT EXISTS "tags_write_side_id_key" ON "tags" ("write_side_id");

-- ---------------------------------------------------------------- anime_tags
-- 0..1: how strongly the title carries the tag. 1 for every genres-derived
-- link, which is what MyAnimeList's unranked genre list amounts to.
ALTER TABLE "anime_tags" ADD COLUMN IF NOT EXISTS "score" real NOT NULL DEFAULT 1;
ALTER TABLE "anime_tags" ADD COLUMN IF NOT EXISTS "is_spoiler" boolean NOT NULL DEFAULT false;
-- e.g. {myanimelist,anilist}. NULL marks a genres-derived link; see above.
ALTER TABLE "anime_tags" ADD COLUMN IF NOT EXISTS "sources" text[];

-- ---------------------------------------------------------------- work_tags
-- media_tag rows for works. Only ever written from media_tag, so sources is
-- never NULL here.
CREATE TABLE IF NOT EXISTS "work_tags" (
    "work_id"    varchar(36) NOT NULL,
    "tag_id"     bigint      NOT NULL,
    "score"      real        NOT NULL DEFAULT 1,
    "is_spoiler" boolean     NOT NULL DEFAULT false,
    "sources"    text[]      NOT NULL DEFAULT '{}',
    "created_at" timestamptz DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "work_tags_pkey" PRIMARY KEY ("work_id", "tag_id")
);

-- The primary key serves lookups by work; this serves "every work with tag X"
-- and the deletes anime-sync issues when a tag is removed.
CREATE INDEX IF NOT EXISTS "idx_work_tags_tag_id" ON "work_tags" ("tag_id");
