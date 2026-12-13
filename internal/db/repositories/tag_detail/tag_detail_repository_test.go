package tag_detail_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weeb-vip/anime-api/config"
	"github.com/weeb-vip/anime-api/internal/db"
	"github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
)

// Integration test against a migrated Postgres (docker-compose, port 3306 as
// the other repository tests use). Skipped with -short.
func setupTestDB(t *testing.T) *db.DB {
	cfg := config.DBConfig{
		Host:     "localhost",
		Port:     3306,
		User:     "weeb",
		Password: "mysecretpassword",
		DataBase: "weeb",
		SSLMode:  "disable",
	}

	database := db.NewDatabase(cfg)
	require.NotNil(t, database)

	sqlDB, err := database.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Ping(), "Database should be accessible")

	return database
}

func TestTagDetailRepository(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	database := setupTestDB(t)
	repo := tag_detail.NewTagDetailRepository(database)
	ctx := context.Background()

	cleanup := func() {
		database.DB.Exec("DELETE FROM anime_tags WHERE anime_id LIKE ?", "test-tagdetail-%")
		database.DB.Exec("DELETE FROM work_tags WHERE work_id LIKE ?", "test-tagdetail-%")
		database.DB.Exec("DELETE FROM tags WHERE name LIKE ?", "test-tagdetail-%")
	}
	cleanup()
	defer cleanup()

	var legacyID, isekaiID, twistID int64
	require.NoError(t, database.DB.Raw(
		"INSERT INTO tags (name) VALUES ('test-tagdetail-Action') RETURNING id").Scan(&legacyID).Error)
	require.NoError(t, database.DB.Raw(
		`INSERT INTO tags (name, slug, category, is_adult, write_side_id)
		 VALUES ('test-tagdetail-Isekai', 'test-tagdetail-isekai', 'theme', false, -9001) RETURNING id`).Scan(&isekaiID).Error)
	require.NoError(t, database.DB.Raw(
		`INSERT INTO tags (name, slug, category, is_adult, write_side_id)
		 VALUES ('test-tagdetail-Twist', 'test-tagdetail-twist', 'content', true, -9002) RETURNING id`).Scan(&twistID).Error)

	// A genres-derived link (defaults, NULL sources) next to two from media_tag.
	require.NoError(t, database.DB.Exec(
		"INSERT INTO anime_tags (anime_id, tag_id) VALUES ('test-tagdetail-a1', ?)", legacyID).Error)
	require.NoError(t, database.DB.Exec(
		`INSERT INTO anime_tags (anime_id, tag_id, score, is_spoiler, sources) VALUES
		 ('test-tagdetail-a1', ?, 0.4, true, '{anilist}'),
		 ('test-tagdetail-a2', ?, 0.7, false, '{myanimelist,anilist}')`, twistID, isekaiID).Error)
	require.NoError(t, database.DB.Exec(
		`INSERT INTO work_tags (work_id, tag_id, score, is_spoiler, sources) VALUES
		 ('test-tagdetail-w1', ?, 0.2, false, '{anilist}'),
		 ('test-tagdetail-w1', ?, 0.9, false, '{anilist}')`, legacyID, isekaiID).Error)

	t.Run("anime, strongest first, spoilers included", func(t *testing.T) {
		got, err := repo.TagDetailsForAnimeIDs(ctx, []string{"test-tagdetail-a1", "test-tagdetail-a2", "test-tagdetail-none"})
		require.NoError(t, err)

		require.Len(t, got["test-tagdetail-a1"], 2)
		first, second := got["test-tagdetail-a1"][0], got["test-tagdetail-a1"][1]
		// Legacy link: default score 1, so it sorts ahead of 0.4.
		assert.Equal(t, "test-tagdetail-Action", first.Name)
		assert.InDelta(t, 1.0, first.Score, 1e-6)
		assert.Nil(t, first.Slug)
		assert.Nil(t, first.Category)
		assert.False(t, first.IsSpoiler)

		assert.Equal(t, "test-tagdetail-Twist", second.Name)
		assert.InDelta(t, 0.4, second.Score, 1e-6)
		assert.True(t, second.IsSpoiler)
		assert.True(t, second.IsAdult)
		require.NotNil(t, second.Slug)
		assert.Equal(t, "test-tagdetail-twist", *second.Slug)
		assert.Equal(t, "content", *second.Category)

		require.Len(t, got["test-tagdetail-a2"], 1)
		assert.Empty(t, got["test-tagdetail-none"])
	})

	t.Run("work", func(t *testing.T) {
		got, err := repo.TagDetailsForWorkIDs(ctx, []string{"test-tagdetail-w1"})
		require.NoError(t, err)

		require.Len(t, got["test-tagdetail-w1"], 2)
		assert.Equal(t, "test-tagdetail-Isekai", got["test-tagdetail-w1"][0].Name)
		assert.Equal(t, "test-tagdetail-Action", got["test-tagdetail-w1"][1].Name)
	})

	t.Run("no ids, no query", func(t *testing.T) {
		got, err := repo.TagDetailsForWorkIDs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}
