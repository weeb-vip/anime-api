package catalogue_stats

import (
	"context"
	"testing"
	"time"

	"github.com/weeb-vip/anime-api/internal/db"
	"github.com/weeb-vip/anime-api/internal/testdb"
)

// Runs against a migrated database when TEST_DB_PORT is set; see
// internal/testdb. Each case runs inside a transaction that is rolled back,
// so the counts are of what the test inserts plus whatever was already there.
func TestCounts(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	now := time.Now().UTC()
	old := now.AddDate(0, -1, 0)
	since := now.AddDate(0, 0, -7)

	before, err := NewCatalogueStatsRepository(database).Counts(ctx, since)
	if err != nil {
		t.Fatalf("counts before: %v", err)
	}

	tx := database.DB.Begin()
	defer tx.Rollback()

	exec := func(sql string, args ...interface{}) {
		t.Helper()
		if err := tx.Exec(sql, args...).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	exec(`INSERT INTO anime (id, title_en, thetvdbid, created_at, updated_at) VALUES
		(gen_random_uuid(), 'new linked', '448120', ?, ?),
		(gen_random_uuid(), 'new blank id', '', ?, ?),
		(gen_random_uuid(), 'old unlinked', NULL, ?, ?)`, now, now, now, now, old, old)
	exec(`INSERT INTO work (id, title_en, type, created_at, updated_at) VALUES
		('w-ov-1', 'new work', 'Manga', ?, ?),
		('w-ov-2', 'old work', 'Manga', ?, ?)`, now, now, old, old)
	// c-ov-1 and c-ov-2 are one character (same MAL id) on two anime.
	exec(`INSERT INTO anime_character (id, anime_id, name, role, mal_character_id, created_at, updated_at) VALUES
		('c-ov-1', 'a1', 'Rin', 'Main', 990001, ?, ?),
		('c-ov-2', 'a2', 'Rin', 'Main', 990001, ?, ?),
		('c-ov-3', 'a1', 'Old', 'Supporting', NULL, ?, ?)`, now, now, now, now, old, old)

	got, err := (&CatalogueStatsRepository{db: &db.DB{DB: tx}}).Counts(ctx, since)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}

	want := CatalogueCounts{
		Anime:                before.Anime + 3,
		AnimeAdded:           before.AnimeAdded + 2,
		AnimeLinkedToTheTVDB: before.AnimeLinkedToTheTVDB + 1,
		Works:                before.Works + 2,
		WorksAdded:           before.WorksAdded + 1,
		Characters:           before.Characters + 2,
		CharactersAdded:      before.CharactersAdded + 1,
	}
	if *got != want {
		t.Errorf("counts = %+v, want %+v", *got, want)
	}
}
