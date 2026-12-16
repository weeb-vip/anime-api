DROP INDEX IF EXISTS "idx_work_status_members";

CREATE INDEX IF NOT EXISTS "idx_work_status_members"
    ON "work" (LOWER("status"), "members" DESC, "id");
