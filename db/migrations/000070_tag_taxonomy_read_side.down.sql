DROP TABLE IF EXISTS "work_tags";

ALTER TABLE "anime_tags" DROP COLUMN IF EXISTS "sources";
ALTER TABLE "anime_tags" DROP COLUMN IF EXISTS "is_spoiler";
ALTER TABLE "anime_tags" DROP COLUMN IF EXISTS "score";

DROP INDEX IF EXISTS "tags_write_side_id_key";
DROP INDEX IF EXISTS "tags_slug_key";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "write_side_id";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "parent_id";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "is_adult";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "description";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "category";
ALTER TABLE "tags" DROP COLUMN IF EXISTS "slug";
