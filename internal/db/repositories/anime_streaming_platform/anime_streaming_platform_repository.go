package anime_streaming_platform

import (
	"context"

	"github.com/weeb-vip/anime-api/internal/db"
)

type AnimeStreamingPlatformRepositoryImpl interface {
	FindByAnimeID(ctx context.Context, animeID string) ([]AnimeStreamingPlatform, error)
	// FindByAnimeIDs is FindByAnimeID for a whole list in one query, keyed by
	// anime id. An anime with no platforms has no key.
	FindByAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]AnimeStreamingPlatform, error)
}

type AnimeStreamingPlatformRepository struct {
	db *db.DB
}

func NewAnimeStreamingPlatformRepository(db *db.DB) AnimeStreamingPlatformRepositoryImpl {
	return &AnimeStreamingPlatformRepository{db: db}
}

func (r *AnimeStreamingPlatformRepository) FindByAnimeID(ctx context.Context, animeID string) ([]AnimeStreamingPlatform, error) {
	var platforms []AnimeStreamingPlatform
	err := r.db.DB.WithContext(ctx).Where("anime_id = ?", animeID).Find(&platforms).Error
	return platforms, err
}

func (r *AnimeStreamingPlatformRepository) FindByAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]AnimeStreamingPlatform, error) {
	byAnime := make(map[string][]AnimeStreamingPlatform)
	if len(animeIDs) == 0 {
		return byAnime, nil
	}

	var platforms []AnimeStreamingPlatform
	if err := r.db.DB.WithContext(ctx).Where("anime_id IN ?", animeIDs).Find(&platforms).Error; err != nil {
		return nil, err
	}

	for _, p := range platforms {
		byAnime[p.AnimeID] = append(byAnime[p.AnimeID], p)
	}

	return byAnime, nil
}
