package resolvers

import (
	"context"

	"github.com/weeb-vip/anime-api/graph/model"
	"github.com/weeb-vip/anime-api/internal/services/catalogue_stats"
)

// AdminCatalogueStats backs the admin overview's catalogue card.
func AdminCatalogueStats(ctx context.Context, svc catalogue_stats.CatalogueStatsServiceImpl, days *int) (*model.AdminCatalogueStats, error) {
	window := catalogue_stats.DefaultDays
	if days != nil {
		window = *days
	}

	counts, err := svc.Counts(ctx, window)
	if err != nil {
		return nil, err
	}

	return &model.AdminCatalogueStats{
		Anime:                int(counts.Anime),
		AnimeAdded:           int(counts.AnimeAdded),
		AnimeLinkedToTheTvdb: int(counts.AnimeLinkedToTheTVDB),
		Works:                int(counts.Works),
		WorksAdded:           int(counts.WorksAdded),
		Characters:           int(counts.Characters),
		CharactersAdded:      int(counts.CharactersAdded),
	}, nil
}
