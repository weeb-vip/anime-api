package cache

import (
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnimeBySeasonWithFields_SameKeyWhateverTheFieldOrder(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}

	a := b.AnimeBySeasonWithFields("FALL_2026", []string{"title_en", "id", "image_url"}, 0)
	c := b.AnimeBySeasonWithFields("FALL_2026", []string{"image_url", "title_en", "id"}, 0)

	assert.Equal(t, a, c)
	assert.Equal(t, "anime-api:anime:season:FALL_2026:fields:id,image_url,title_en", a)
}

func TestAnimeBySeasonWithFields_LeavesTheCallersSliceAlone(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}
	fields := []string{"title_en", "id"}

	b.AnimeBySeasonWithFields("FALL_2026", fields, 0)

	assert.Equal(t, []string{"title_en", "id"}, fields)
}

func TestAnimeBySeasonWithFields_EachLimitGetsItsOwnKey(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}
	fields := []string{"id", "__typename"}

	ten := b.AnimeBySeasonWithFields("FALL_2026", fields, 10)
	all := b.AnimeBySeasonWithFields("FALL_2026", fields, 500)

	assert.NotEqual(t, ten, all, "a 10-title entry must never answer a 500-title request")
	assert.Equal(t, "anime-api:anime:season:FALL_2026:fields:__typename,id:limit:500", all)
	assert.Equal(t, "anime-api:anime:season:FALL_2026:all", b.AnimeBySeasonWithFields("FALL_2026", nil, 0))
}

func TestAnimeBySeasonWithFields_StillMatchesTheSeasonPattern(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}
	key := b.AnimeBySeasonWithFields("FALL_2026", []string{"id"}, 500)
	matched, err := path.Match(b.AnimeBySeasonPattern("FALL_2026"), key)
	assert.NoError(t, err)
	assert.True(t, matched, "invalidation by season pattern has to keep catching limited keys")
}
