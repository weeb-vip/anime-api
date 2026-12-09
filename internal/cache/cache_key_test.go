package cache

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnimeBySeasonWithFields_SameKeyWhateverTheFieldOrder(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}

	a := b.AnimeBySeasonWithFields("FALL_2026", []string{"title_en", "id", "image_url"})
	c := b.AnimeBySeasonWithFields("FALL_2026", []string{"image_url", "title_en", "id"})

	assert.Equal(t, a, c)
	assert.Equal(t, "anime-api:anime:season:FALL_2026:fields:id,image_url,title_en", a)
}

func TestAnimeBySeasonWithFields_LeavesTheCallersSliceAlone(t *testing.T) {
	b := &CacheKeyBuilder{prefix: "anime-api"}
	fields := []string{"title_en", "id"}

	b.AnimeBySeasonWithFields("FALL_2026", fields)

	assert.Equal(t, []string{"title_en", "id"}, fields)
}
