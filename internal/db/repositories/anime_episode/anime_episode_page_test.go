package anime_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	episodes "github.com/weeb-vip/anime-api/internal/db/repositories/anime_episode"
	"github.com/weeb-vip/anime-api/internal/testdb"
)

func TestFindPageByAnimeID(t *testing.T) {
	database := testdb.Open(t)
	g := database.DB
	animeID := uuid.NewString()
	require.NoError(t, g.Exec(`INSERT INTO anime (id, title_en) VALUES (?, 'Pagination test')`, animeID).Error)
	// Inserted out of order: the page has to sort, not rely on row order.
	for _, n := range []int{3, 1, 5, 2, 4} {
		require.NoError(t, g.Exec(`INSERT INTO episodes (id, anime_id, episode) VALUES (?, ?, ?)`, uuid.NewString(), animeID, n).Error)
	}
	defer func() {
		g.Exec(`DELETE FROM episodes WHERE anime_id = ?`, animeID)
		g.Exec(`DELETE FROM anime WHERE id = ?`, animeID)
	}()

	repo := episodes.NewAnimeEpisodeRepository(database)
	ctx := context.Background()
	numbers := func(list []*episodes.AnimeEpisode) []int {
		out := make([]int, len(list))
		for i, e := range list {
			out[i] = *e.Episode
		}
		return out
	}

	first, total, err := repo.FindPageByAnimeID(ctx, animeID, false, 0, 2)
	require.NoError(t, err)
	assert.EqualValues(t, 5, total)
	assert.Equal(t, []int{1, 2}, numbers(first))

	last, _, err := repo.FindPageByAnimeID(ctx, animeID, false, 4, 2)
	require.NoError(t, err)
	assert.Equal(t, []int{5}, numbers(last))

	newest, _, err := repo.FindPageByAnimeID(ctx, animeID, true, 0, 3)
	require.NoError(t, err)
	assert.Equal(t, []int{5, 4, 3}, numbers(newest))
}
