// Package tag_detail reads a title's tags with everything the taxonomy knows
// about them -- slug, category, adult flag -- and how strongly the title
// carries each one. It serves Anime.tagDetails, Work.tagDetails and Work.tags.
//
// Anime.tags keeps its own, older path through anime_tag: it returns names
// only and has callers that must not see its shape or cost change.
package tag_detail

import (
	"context"
	"strconv"

	"github.com/weeb-vip/anime-api/internal/db"
)

// TagDetail is one tag on one title.
type TagDetail struct {
	// MediaID is the anime or work the row belongs to; it is how a batch is
	// split back into one list per title.
	MediaID string `gorm:"column:media_id"`
	// Slug and Category are NULL for tags known only by name, which is every
	// tag derived from anime.genres before the scraper's taxonomy reached this
	// store.
	Slug     *string `gorm:"column:slug"`
	Name     string  `gorm:"column:name"`
	Category *string `gorm:"column:category"`
	IsAdult  bool    `gorm:"column:is_adult"`
	// float32 because the column is real. Widening it to float64 here would
	// turn 0.9 into 0.8999999761581421 on the wire; see Score64.
	Score     float32 `gorm:"column:score"`
	IsSpoiler bool    `gorm:"column:is_spoiler"`
}

type TagDetailRepositoryImpl interface {
	// TagDetailsForAnimeIDs and TagDetailsForWorkIDs return every tag on each
	// title, spoilers included, strongest first. Filtering spoilers is the
	// caller's: one batch then serves both values of includeSpoilers.
	TagDetailsForAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]TagDetail, error)
	TagDetailsForWorkIDs(ctx context.Context, workIDs []string) (map[string][]TagDetail, error)
}

type TagDetailRepository struct {
	db *db.DB
}

func NewTagDetailRepository(database *db.DB) TagDetailRepositoryImpl {
	return &TagDetailRepository{db: database}
}

func (r *TagDetailRepository) TagDetailsForAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]TagDetail, error) {
	return r.tagDetails(ctx, "anime_tags", "anime_id", animeIDs)
}

func (r *TagDetailRepository) TagDetailsForWorkIDs(ctx context.Context, workIDs []string) (map[string][]TagDetail, error) {
	return r.tagDetails(ctx, "work_tags", "work_id", workIDs)
}

// tagDetails is the one query behind both kinds. table and idColumn are never
// caller input -- only the two constants above -- so building the statement
// from them is safe.
//
// Ordered here rather than in Go so a title's list arrives ready: strongest
// first, then by name so equal scores (every genres-derived link has 1) come
// out in a stable order instead of whatever the join produced.
func (r *TagDetailRepository) tagDetails(ctx context.Context, table, idColumn string, ids []string) (map[string][]TagDetail, error) {
	out := make(map[string][]TagDetail)
	if len(ids) == 0 {
		return out, nil
	}

	var rows []TagDetail
	err := r.db.DB.WithContext(ctx).Table(table+" AS x").
		Select("x."+idColumn+" AS media_id, tags.slug, tags.name, tags.category, tags.is_adult, x.score, x.is_spoiler").
		Joins("JOIN tags ON tags.id = x.tag_id").
		Where("x."+idColumn+" IN ?", ids).
		Order("x." + idColumn + ", x.score DESC, tags.name").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		out[row.MediaID] = append(out[row.MediaID], row)
	}

	return out, nil
}

// Score64 is Score as the float64 GraphQL wants, by way of its shortest
// decimal form, so a stored 0.9 is sent as 0.9 rather than as the nearest
// float64 to the float32 nearest 0.9.
func (t TagDetail) Score64() float64 {
	f, err := strconv.ParseFloat(strconv.FormatFloat(float64(t.Score), 'g', -1, 32), 64)
	if err != nil {
		return float64(t.Score)
	}

	return f
}

// WithoutSpoilers drops the tags marked as spoilers, keeping the order.
func WithoutSpoilers(tags []TagDetail) []TagDetail {
	out := make([]TagDetail, 0, len(tags))
	for _, t := range tags {
		if !t.IsSpoiler {
			out = append(out, t)
		}
	}

	return out
}
