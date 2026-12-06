package anime

import (
	"context"
	"time"

	"github.com/weeb-vip/anime-api/metrics"
)

// FindPageByAnimeID returns one page of an anime's episodes, ordered by episode
// number, and how many episodes it has in total. newestFirst reverses the
// order, for a list that leads with the latest episode.
//
// Not cached: the full-list method's cache entry is per anime, and a page is a
// small indexed read that does not need one.
func (a *AnimeEpisodeRepository) FindPageByAnimeID(
	ctx context.Context,
	animeID string,
	newestFirst bool,
	offset int,
	limit int,
) ([]*AnimeEpisode, int64, error) {
	startTime := time.Now()
	record := func(result string) {
		metrics.GetAppMetrics().DatabaseMetric(float64(time.Since(startTime).Milliseconds()), "anime_episodes", "select", result)
	}

	var total int64
	if err := a.db.DB.WithContext(ctx).Model(&AnimeEpisode{}).Where("anime_id = ?", animeID).Count(&total).Error; err != nil {
		record(metrics.Error)
		return nil, 0, err
	}

	order := "episode ASC"
	if newestFirst {
		order = "episode DESC"
	}

	var episodes []*AnimeEpisode
	err := a.db.DB.WithContext(ctx).
		Where("anime_id = ?", animeID).
		Order(order).
		Order("id ASC").
		Offset(offset).
		Limit(limit).
		Find(&episodes).Error
	if err != nil {
		record(metrics.Error)
		return nil, 0, err
	}

	record(metrics.Success)
	return episodes, total, nil
}
