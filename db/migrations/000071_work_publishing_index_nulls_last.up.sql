-- Rebuilds idx_work_status_members (000065) with NULLS LAST.
--
-- The homepage's Still Publishing shelf now asks for
-- `WHERE LOWER(status) = 'publishing' ORDER BY members DESC NULLS LAST, id`.
-- It used to omit NULLS LAST, and postgres puts nulls first on DESC, so works
-- with no member count led the shelf. The old index was built the same way
-- (nulls first), and an index with the other null ordering cannot serve the new
-- ORDER BY -- the query would fall back to sorting every publishing row.
--
-- Drop and create rather than create-then-rename: the table is small enough
-- that the brief window without the index costs one slower query at most.
DROP INDEX IF EXISTS "idx_work_status_members";

CREATE INDEX IF NOT EXISTS "idx_work_status_members"
    ON "work" (LOWER("status"), "members" DESC NULLS LAST, "id");
