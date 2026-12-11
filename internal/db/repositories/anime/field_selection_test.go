package anime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPlainColumns_SitemapSelectionReadsOnlyItsColumns(t *testing.T) {
	fs := NewFieldSelection([]string{"id", "slug", "updatedAt", "description", "animeStatus"})

	columns, ok := fs.PlainColumns()

	assert.True(t, ok)
	// Table order, not request order, so the statement is stable.
	assert.Equal(t, []string{"id", "url_slug", "synopsis", "status", "updated_at"}, columns)
}

func TestPlainColumns_AlwaysIncludesID(t *testing.T) {
	columns, ok := NewFieldSelection([]string{"slug"}).PlainColumns()

	assert.True(t, ok)
	assert.Equal(t, []string{"id", "url_slug"}, columns)
}

func TestPlainColumns_IgnoresTypename(t *testing.T) {
	columns, ok := NewFieldSelection([]string{"__typename", "slug"}).PlainColumns()

	assert.True(t, ok)
	assert.Equal(t, []string{"id", "url_slug"}, columns)
}

// Fields BuildSelectClause silently drops. Here they must map, or the projected
// path would serve them null.
func TestPlainColumns_MapsFieldsTheSeasonMappingMisses(t *testing.T) {
	columns, ok := NewFieldSelection([]string{"type", "malId", "seasonNumber"}).PlainColumns()

	assert.True(t, ok)
	assert.Equal(t, []string{"id", "mal_id", "type", "season_number"}, columns)
}

func TestPlainColumns_RefusesWhenAFieldNeedsItsOwnResolver(t *testing.T) {
	for _, field := range []string{
		"tags", "episodes", "sourceWork", "scheduleInfo", "streamingPlatforms",
		"fanart", "seasons", "relatedAnime", "nextEpisode",
	} {
		t.Run(field, func(t *testing.T) {
			columns, ok := NewFieldSelection([]string{"id", "slug", field}).PlainColumns()

			assert.False(t, ok)
			assert.Nil(t, columns)
		})
	}
}

func TestPlainColumns_RefusesAnUnknownField(t *testing.T) {
	_, ok := NewFieldSelection([]string{"id", "somethingAddedLater"}).PlainColumns()

	assert.False(t, ok)
}

func TestPlainColumns_RefusesWhenNothingIsKnown(t *testing.T) {
	var nilSelection *FieldSelection
	_, ok := nilSelection.PlainColumns()
	assert.False(t, ok)

	_, ok = NewFieldSelection(nil).PlainColumns()
	assert.False(t, ok)
}
