// Package catalogue_stats counts what the catalogue holds, for the admin
// overview.
package catalogue_stats

import (
	"context"
	"time"

	"github.com/weeb-vip/anime-api/internal/db"
	"github.com/weeb-vip/anime-api/metrics"
)

// CatalogueCounts is the totals of the admin overview. The *Added fields
// count rows created at or after the since passed to Counts.
type CatalogueCounts struct {
	Anime                int64
	AnimeAdded           int64
	AnimeLinkedToTheTVDB int64
	Works                int64
	WorksAdded           int64
	Characters           int64
	CharactersAdded      int64
}

type CatalogueStatsRepositoryImpl interface {
	Counts(ctx context.Context, since time.Time) (*CatalogueCounts, error)
}

type CatalogueStatsRepository struct {
	db *db.DB
}

func NewCatalogueStatsRepository(db *db.DB) CatalogueStatsRepositoryImpl {
	return &CatalogueStatsRepository{db: db}
}

// countsSQL is one round trip of plain counts over three tables of tens to a
// few hundred thousand rows -- cheap enough for an admin page that polls
// rarely, so nothing is cached.
//
// A character can still have one row per anime from before migration 000069
// gave characters an identity, so characters are counted once per MyAnimeList
// character id, and rows without one count individually.
const countsSQL = `
SELECT
    (SELECT COUNT(*) FROM anime) AS anime,
    (SELECT COUNT(*) FROM anime WHERE created_at >= @since) AS anime_added,
    (SELECT COUNT(*) FROM anime WHERE thetvdbid IS NOT NULL AND thetvdbid <> '') AS anime_linked_to_the_tvdb,
    (SELECT COUNT(*) FROM work) AS works,
    (SELECT COUNT(*) FROM work WHERE created_at >= @since) AS works_added,
    (SELECT COUNT(DISTINCT COALESCE(mal_character_id::text, id)) FROM anime_character) AS characters,
    (SELECT COUNT(DISTINCT COALESCE(mal_character_id::text, id)) FROM anime_character WHERE created_at >= @since) AS characters_added
`

func (r *CatalogueStatsRepository) Counts(ctx context.Context, since time.Time) (*CatalogueCounts, error) {
	startTime := time.Now()

	var out CatalogueCounts

	err := r.db.DB.WithContext(ctx).Raw(countsSQL, map[string]interface{}{"since": since}).Scan(&out).Error
	if err != nil {
		metrics.GetAppMetrics().DatabaseSince(startTime, "catalogue_stats", metrics.MethodSelect, metrics.Error)
		return nil, err
	}

	metrics.GetAppMetrics().DatabaseSince(startTime, "catalogue_stats", metrics.MethodSelect, metrics.Success)
	return &out, nil
}
