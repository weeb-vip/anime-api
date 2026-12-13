package graph

import (
	"context"
	"time"

	"github.com/weeb-vip/anime-api/config"
	"github.com/weeb-vip/anime-api/internal/cache"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_fanart"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_schedule"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_streaming_platform"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_tag"
	"github.com/weeb-vip/anime-api/internal/db/repositories/episode_air_time"
	"github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
	"github.com/weeb-vip/anime-api/internal/services/anime"
	"github.com/weeb-vip/anime-api/internal/services/anime_character"
	anime_character_staff_link2 "github.com/weeb-vip/anime-api/internal/services/anime_character_staff_link"
	"github.com/weeb-vip/anime-api/internal/services/anime_season"
	"github.com/weeb-vip/anime-api/internal/services/anime_staff"
	"github.com/weeb-vip/anime-api/internal/services/catalogue_stats"
	"github.com/weeb-vip/anime-api/internal/services/episodes"
	"github.com/weeb-vip/anime-api/internal/services/work"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

// CacheServiceInterface defines the methods needed for caching
type CacheServiceInterface interface {
	GetJSON(ctx context.Context, key string, dest interface{}) error
	SetJSON(ctx context.Context, key string, value interface{}, ttl time.Duration) error
	GetKeyBuilder() *cache.CacheKeyBuilder
	GetCurrentlyAiringTTL() time.Duration
}

type Resolver struct {
	Config                             config.Config
	AnimeService                       anime.AnimeServiceImpl
	AnimeEpisodeService                episodes.AnimeEpisodeServiceImpl
	AnimeCharacterService              anime_character.AnimeCharacterServiceImpl
	AnimeCharacterWithStaffLinkService anime_character_staff_link2.AnimeCharacterStaffLinkImpl
	AnimeStaffService                  anime_staff.AnimeStaffServiceImpl
	AnimeSeasonService                 anime_season.AnimeSeasonServiceImpl
	WorkService                        work.WorkServiceImpl
	CatalogueStatsService              catalogue_stats.CatalogueStatsServiceImpl
	AnimeTagRepository                 anime_tag.AnimeTagRepositoryImpl
	TagDetailRepository                tag_detail.TagDetailRepositoryImpl
	AnimeScheduleRepository            anime_schedule.AnimeScheduleRepositoryImpl
	AnimeStreamingPlatformRepository   anime_streaming_platform.AnimeStreamingPlatformRepositoryImpl
	AnimeFanartRepository              anime_fanart.AnimeFanartRepositoryImpl
	EpisodeAirTimeRepository           episode_air_time.EpisodeAirTimeRepositoryImpl
	CacheService                       CacheServiceInterface
	Context                            context.Context
}
