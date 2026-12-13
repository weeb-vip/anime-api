package handlers

import (
	"context"
	"net/http"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/weeb-vip/anime-api/config"
	"github.com/weeb-vip/anime-api/graph"
	"github.com/weeb-vip/anime-api/graph/generated"
	"github.com/weeb-vip/anime-api/http/handlers/requestinfo"
	"github.com/weeb-vip/anime-api/http/middleware"
	"github.com/weeb-vip/anime-api/internal/cache"
	"github.com/weeb-vip/anime-api/internal/db"
	anime2 "github.com/weeb-vip/anime-api/internal/db/repositories/anime"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character_staff_link"
	anime3 "github.com/weeb-vip/anime-api/internal/db/repositories/anime_episode"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_fanart"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_schedule"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_season"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_staff"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_streaming_platform"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_tag"
	cataloguestatsrepo "github.com/weeb-vip/anime-api/internal/db/repositories/catalogue_stats"
	"github.com/weeb-vip/anime-api/internal/db/repositories/episode_air_time"
	"github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
	workrepo "github.com/weeb-vip/anime-api/internal/db/repositories/work"
	"github.com/weeb-vip/anime-api/internal/directives"
	"github.com/weeb-vip/anime-api/internal/loaders"
	"github.com/weeb-vip/anime-api/internal/logger"
	"github.com/weeb-vip/anime-api/internal/services/anime"
	anime_character2 "github.com/weeb-vip/anime-api/internal/services/anime_character"
	anime_character_staff_link2 "github.com/weeb-vip/anime-api/internal/services/anime_character_staff_link"
	anime_season_service "github.com/weeb-vip/anime-api/internal/services/anime_season"
	anime_staff2 "github.com/weeb-vip/anime-api/internal/services/anime_staff"
	cataloguestatsservice "github.com/weeb-vip/anime-api/internal/services/catalogue_stats"
	"github.com/weeb-vip/anime-api/internal/services/episodes"
	workservice "github.com/weeb-vip/anime-api/internal/services/work"
)

func BuildRootHandler(conf config.Config) http.Handler {
	database := db.NewDatabase(conf.DBConfig)

	// Initialize cache if enabled
	log := logger.FromCtx(context.Background())
	log.Info().
		Bool("redis_enabled", conf.RedisConfig.Enabled).
		Str("redis_host", conf.RedisConfig.Host).
		Str("redis_port", conf.RedisConfig.Port).
		Int("redis_db", conf.RedisConfig.DB).
		Msg("Cache configuration")

	cacheInstance, err := cache.NewCache(conf)
	if err != nil {
		log.Error().Err(err).Msg("Failed to initialize cache, continuing without caching")
		cacheInstance = cache.NewNoOpCache()
	} else if conf.RedisConfig.Enabled {
		log.Info().Msg("Redis cache successfully initialized")
	} else {
		log.Info().Msg("Cache disabled by configuration")
	}
	cacheService := cache.NewUltraOptimizedCacheService(cacheInstance, conf.RedisConfig)

	// Initialize repositories
	var animeRepository anime2.AnimeRepositoryImpl
	var episodeRepository anime3.AnimeEpisodeRepositoryImpl

	log.Info().Bool("cache_enabled", conf.RedisConfig.Enabled).Msg("Cache configuration status")

	if conf.RedisConfig.Enabled {
		log.Info().Msg("Cache enabled, using repositories with caching")

		// Use repositories with caching when enabled
		animeRepository = anime2.NewAnimeRepositoryWithCache(database, cacheService.CompressedCacheService.CacheService)
		episodeRepository = anime3.NewAnimeEpisodeRepositoryWithCache(database, cacheService.CompressedCacheService.CacheService)
	} else {
		log.Info().Msg("Cache disabled, using direct database repositories")

		// Use direct repositories when caching is disabled
		animeRepository = anime2.NewAnimeRepository(database)
		episodeRepository = anime3.NewAnimeEpisodeRepository(database)
	}

	animeService := anime.NewAnimeService(animeRepository)
	animeEpisodeService := episodes.NewAnimeEpisodeService(episodeRepository)
	animeCharacterRepository := anime_character.NewAnimeCharacterRepository(database)
	animeCharacterService := anime_character2.NewAnimeCharacterService(animeCharacterRepository)
	animeCharacterWithStaffLinkRepository := anime_character_staff_link.NewAnimeCharacterStaffLinkRepository(database)
	animeCharacterWithStaffLinkService := anime_character_staff_link2.NewAnimeCharacterStaffLinkService(animeCharacterWithStaffLinkRepository)
	animeStaffRepository := anime_staff.NewAnimeStaffRepository(database)
	animeStaffService := anime_staff2.NewAnimeStaffService(animeStaffRepository)
	animeSeasonRepository := anime_season.NewAnimeSeasonRepository(database)
	animeSeasonService := anime_season_service.NewAnimeSeasonService(animeSeasonRepository)
	animeTagRepository := anime_tag.NewAnimeTagRepository(database)
	tagDetailRepository := tag_detail.NewTagDetailRepository(database)
	animeScheduleRepository := anime_schedule.NewAnimeScheduleRepository(database)
	animeStreamingPlatformRepository := anime_streaming_platform.NewAnimeStreamingPlatformRepository(database)
	animeFanartRepository := anime_fanart.NewAnimeFanartRepository(database)
	episodeAirTimeRepository := episode_air_time.NewEpisodeAirTimeRepository(database)
	workService := workservice.NewWorkService(workrepo.NewWorkRepository(database))
	catalogueStatsService := cataloguestatsservice.NewCatalogueStatsService(cataloguestatsrepo.NewCatalogueStatsRepository(database))
	resolvers := &graph.Resolver{
		Config:                             conf,
		AnimeService:                       animeService,
		AnimeEpisodeService:                animeEpisodeService,
		AnimeCharacterService:              animeCharacterService,
		AnimeCharacterWithStaffLinkService: animeCharacterWithStaffLinkService,
		AnimeStaffService:                  animeStaffService,
		AnimeSeasonService:                 animeSeasonService,
		AnimeTagRepository:                 animeTagRepository,
		TagDetailRepository:                tagDetailRepository,
		AnimeScheduleRepository:            animeScheduleRepository,
		AnimeStreamingPlatformRepository:   animeStreamingPlatformRepository,
		AnimeFanartRepository:              animeFanartRepository,
		EpisodeAirTimeRepository:           episodeAirTimeRepository,
		WorkService:                        workService,
		CatalogueStatsService:              catalogueStatsService,
	}

	cfg := generated.Config{Resolvers: resolvers, Directives: directives.GetDirectives()}

	srv := handler.NewDefaultServer(generated.NewExecutableSchema(cfg))

	// Add GraphQL tracing extension
	srv.Use(&middleware.GraphQLTracingExtension{})

	// Loaders are per-request, so they wrap the handler rather than living on
	// the resolver: one set must not outlive the request that created it.
	// requestinfo puts the gateway's identity headers on the context for
	// directives such as @hasRole.
	return requestinfo.Handler()(loaders.Middleware(animeService, loaders.Batchers{
		Tags:               animeTagRepository,
		StreamingPlatforms: animeStreamingPlatformRepository,
		TagDetails:         tagDetailRepository,
	}, srv))
}

func BuildRootHandlerWithContext(ctx context.Context, conf config.Config) http.Handler {
	database := db.NewDatabase(conf.DBConfig)

	// Initialize cache if enabled
	cacheInstance, err := cache.NewCache(conf)
	if err != nil {
		log := logger.FromCtx(ctx)
		log.Error().Err(err).Msg("Failed to initialize cache, continuing without caching")
		cacheInstance = cache.NewNoOpCache()
	}
	cacheService := cache.NewUltraOptimizedCacheService(cacheInstance, conf.RedisConfig)

	// Initialize repositories
	var animeRepository anime2.AnimeRepositoryImpl
	var episodeRepository anime3.AnimeEpisodeRepositoryImpl

	log := logger.FromCtx(ctx)
	log.Info().Bool("cache_enabled", conf.RedisConfig.Enabled).Msg("Cache configuration status")

	if conf.RedisConfig.Enabled {
		log.Info().Msg("Cache enabled, using repositories with caching")

		// Use repositories with caching when enabled
		animeRepository = anime2.NewAnimeRepositoryWithCache(database, cacheService.CompressedCacheService.CacheService)
		episodeRepository = anime3.NewAnimeEpisodeRepositoryWithCache(database, cacheService.CompressedCacheService.CacheService)
	} else {
		log.Info().Msg("Cache disabled, using direct database repositories")

		// Use direct repositories when caching is disabled
		animeRepository = anime2.NewAnimeRepository(database)
		episodeRepository = anime3.NewAnimeEpisodeRepository(database)
	}

	animeService := anime.NewAnimeService(animeRepository)
	animeEpisodeService := episodes.NewAnimeEpisodeService(episodeRepository)
	animeCharacterRepository := anime_character.NewAnimeCharacterRepository(database)
	animeCharacterService := anime_character2.NewAnimeCharacterService(animeCharacterRepository)
	animeCharacterWithStaffLinkRepository := anime_character_staff_link.NewAnimeCharacterStaffLinkRepository(database)
	animeCharacterWithStaffLinkService := anime_character_staff_link2.NewAnimeCharacterStaffLinkService(animeCharacterWithStaffLinkRepository)
	animeStaffRepository := anime_staff.NewAnimeStaffRepository(database)
	animeStaffService := anime_staff2.NewAnimeStaffService(animeStaffRepository)
	animeSeasonRepository := anime_season.NewAnimeSeasonRepository(database)
	animeSeasonService := anime_season_service.NewAnimeSeasonService(animeSeasonRepository)
	animeTagRepository := anime_tag.NewAnimeTagRepository(database)
	tagDetailRepository := tag_detail.NewTagDetailRepository(database)
	animeScheduleRepository := anime_schedule.NewAnimeScheduleRepository(database)
	animeStreamingPlatformRepository := anime_streaming_platform.NewAnimeStreamingPlatformRepository(database)
	animeFanartRepository := anime_fanart.NewAnimeFanartRepository(database)
	episodeAirTimeRepository := episode_air_time.NewEpisodeAirTimeRepository(database)
	workService := workservice.NewWorkService(workrepo.NewWorkRepository(database))
	catalogueStatsService := cataloguestatsservice.NewCatalogueStatsService(cataloguestatsrepo.NewCatalogueStatsRepository(database))
	resolvers := &graph.Resolver{
		Config:                             conf,
		AnimeService:                       animeService,
		AnimeEpisodeService:                animeEpisodeService,
		AnimeCharacterService:              animeCharacterService,
		AnimeCharacterWithStaffLinkService: animeCharacterWithStaffLinkService,
		AnimeStaffService:                  animeStaffService,
		AnimeSeasonService:                 animeSeasonService,
		AnimeTagRepository:                 animeTagRepository,
		TagDetailRepository:                tagDetailRepository,
		AnimeScheduleRepository:            animeScheduleRepository,
		AnimeStreamingPlatformRepository:   animeStreamingPlatformRepository,
		AnimeFanartRepository:              animeFanartRepository,
		EpisodeAirTimeRepository:           episodeAirTimeRepository,
		WorkService:                        workService,
		CatalogueStatsService:              catalogueStatsService,
		CacheService:                       cacheService,
		Context:                            ctx,
	}

	cfg := generated.Config{Resolvers: resolvers, Directives: directives.GetDirectives()}

	srv := handler.NewDefaultServer(generated.NewExecutableSchema(cfg))

	// Add GraphQL tracing extension
	srv.Use(&middleware.GraphQLTracingExtension{})

	// Loaders are per-request, so they wrap the handler rather than living on
	// the resolver: one set must not outlive the request that created it.
	// requestinfo puts the gateway's identity headers on the context for
	// directives such as @hasRole.
	return requestinfo.Handler()(loaders.Middleware(animeService, loaders.Batchers{
		Tags:               animeTagRepository,
		StreamingPlatforms: animeStreamingPlatformRepository,
		TagDetails:         tagDetailRepository,
	}, srv))
}
