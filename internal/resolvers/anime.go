package resolvers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/weeb-vip/anime-api/graph/model"
	"github.com/weeb-vip/anime-api/internal/cache"
	anime2 "github.com/weeb-vip/anime-api/internal/db/repositories/anime"
	"github.com/weeb-vip/anime-api/internal/loaders"
	"github.com/weeb-vip/anime-api/internal/services"
	"github.com/weeb-vip/anime-api/internal/services/anime"
	"github.com/weeb-vip/anime-api/metrics"
	"github.com/weeb-vip/anime-api/tracing"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// CacheServiceInterface defines the methods needed for caching
type CacheServiceInterface interface {
	GetJSON(ctx context.Context, key string, dest interface{}) error
	SetJSON(ctx context.Context, key string, value interface{}, ttl time.Duration) error
	GetKeyBuilder() *cache.CacheKeyBuilder
	GetCurrentlyAiringTTL() time.Duration
}

// recordTypeToString maps the entity's RECORD_TYPE to a plain nullable string
// for GraphQL. Kept as a helper rather than inlined because both converters
// need it and a divergence between them is exactly the kind of thing that goes
// unnoticed.
func recordTypeToString(t *anime2.RECORD_TYPE) *string {
	if t == nil {
		return nil
	}
	s := string(*t)
	return &s
}

func transformAnimeToGraphQL(animeEntity anime2.Anime) (*model.Anime, error) {

	var studios []string
	if animeEntity.Studios != nil {
		err := json.Unmarshal([]byte(*animeEntity.Studios), &studios)
		if err != nil {
			return nil, err
		}
	}

	var titleSynonyms []string
	if animeEntity.TitleSynonyms != nil {
		err := json.Unmarshal([]byte(*animeEntity.TitleSynonyms), &titleSynonyms)
		if err != nil {
			return nil, err
		}
	}

	var licensors []string
	if animeEntity.Licensors != nil {
		err := json.Unmarshal([]byte(*animeEntity.Licensors), &licensors)
		if err != nil {
			return nil, err
		}
	}

	var startDate *time.Time
	if animeEntity.StartDate != nil {
		startDateTime, err := time.Parse("2006-01-02 15:04:05", *animeEntity.StartDate)
		if err != nil {
			return nil, err
		}
		startDate = &startDateTime
	}

	var endDate *time.Time
	if animeEntity.EndDate != nil {
		endDateTime, err := time.Parse("2006-01-02 15:04:05", *animeEntity.EndDate)
		if err != nil {
			return nil, err
		}
		endDate = &endDateTime
	}

	// Convert preloaded episodes if they exist
	var episodes []*model.Episode
	if animeEntity.AnimeEpisodes != nil {
		// Initialize empty slice to ensure it's not nil even if no episodes
		episodes = make([]*model.Episode, 0, len(animeEntity.AnimeEpisodes))
		for _, episodeEntity := range animeEntity.AnimeEpisodes {
			// Calculate air time with timezone conversion if broadcast info is available
			var airTime *time.Time
			if episodeEntity.Aired != nil && animeEntity.Broadcast != nil {
				airTime = services.ParseAirTime(episodeEntity.Aired, animeEntity.Broadcast)
			}

			episode := &model.Episode{
				ID:            episodeEntity.ID,
				AnimeID:       episodeEntity.AnimeID,
				EpisodeNumber: episodeEntity.Episode,
				TitleEn:       episodeEntity.TitleEn,
				TitleJp:       episodeEntity.TitleJp,
				AirDate:       episodeEntity.Aired,
				AirTime:       airTime,
				Synopsis:      episodeEntity.Synopsis,
				CreatedAt:     episodeEntity.CreatedAt.Format("2006-01-02 15:04:05"),
				UpdatedAt:     episodeEntity.UpdatedAt.Format("2006-01-02 15:04:05"),
			}
			episodes = append(episodes, episode)
		}
	}

	// Convert numeric rating to string for GraphQL
	var ratingStr *string
	if animeEntity.Rating != nil {
		ratingString := fmt.Sprintf("%.1f", *animeEntity.Rating)
		ratingStr = &ratingString
	}

	return &model.Anime{
		ID:            animeEntity.ID,
		Anidbid:       animeEntity.AnidbID,
		Thetvdbid:     animeEntity.TheTVDBID,
		SourceWorkID:  animeEntity.SourceWorkID,
		Slug:          animeEntity.UrlSlug,
		Type:          recordTypeToString(animeEntity.Type),
		MalID:         animeEntity.MalID,
		TitleEn:       animeEntity.TitleEn,
		TitleJp:       animeEntity.TitleJp,
		TitleKanji:    animeEntity.TitleKanji,
		TitleRomaji:   animeEntity.TitleRomaji,
		TitleSynonyms: titleSynonyms,
		Description:   animeEntity.Synopsis,
		EpisodeCount:  animeEntity.Episodes,
		SeasonNumber:  animeEntity.SeasonNumber,
		Episodes:      episodes, // Add preloaded episodes
		Duration:      animeEntity.Duration,
		Studios:       studios,
		Rating:        ratingStr,
		AnimeStatus:   animeEntity.Status,
		ImageURL:      animeEntity.ImageURL,
		StartDate:     startDate,
		EndDate:       endDate,
		Broadcast:     animeEntity.Broadcast,
		Source:        animeEntity.Source,
		Licensors:     licensors,
		Ranking:       animeEntity.Ranking,
		CreatedAt:     animeEntity.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:     animeEntity.UpdatedAt.Format("2006-01-02 15:04:05"),
	}, nil
}

func transformAnimeToGraphQLWithEpisode(animeEntity anime2.AnimeWithNextEpisode) (*model.Anime, error) {

	var studios []string
	if animeEntity.Studios != nil {
		err := json.Unmarshal([]byte(*animeEntity.Studios), &studios)
		if err != nil {
			return nil, err
		}
	}

	var titleSynonyms []string
	if animeEntity.TitleSynonyms != nil {
		err := json.Unmarshal([]byte(*animeEntity.TitleSynonyms), &titleSynonyms)
		if err != nil {
			return nil, err
		}
	}

	var licensors []string
	if animeEntity.Licensors != nil {
		err := json.Unmarshal([]byte(*animeEntity.Licensors), &licensors)
		if err != nil {
			return nil, err
		}
	}

	var startDate *time.Time
	if animeEntity.StartDate != nil {
		startDateTime, err := time.Parse("2006-01-02 15:04:05", *animeEntity.StartDate)
		if err != nil {
			return nil, err
		}
		startDate = &startDateTime
	}

	var endDate *time.Time
	if animeEntity.EndDate != nil {
		endDateTime, err := time.Parse("2006-01-02 15:04:05", *animeEntity.EndDate)
		if err != nil {
			return nil, err
		}
		endDate = &endDateTime
	}

	var nextEpisode *model.Episode

	if animeEntity.NextEpisode != nil {
		nextEpisodeEntity := animeEntity.NextEpisode

		// Calculate air time with timezone conversion if broadcast info is available
		var airTime *time.Time
		if nextEpisodeEntity.Aired != nil && animeEntity.Broadcast != nil {
			airTime = services.ParseAirTime(nextEpisodeEntity.Aired, animeEntity.Broadcast)
		}

		nextEpisode = &model.Episode{
			ID:            nextEpisodeEntity.ID,
			AnimeID:       nextEpisodeEntity.AnimeID,
			EpisodeNumber: nextEpisodeEntity.Episode,
			TitleEn:       nextEpisodeEntity.TitleEn,
			TitleJp:       nextEpisodeEntity.TitleJp,
			AirDate:       nextEpisodeEntity.Aired,
			AirTime:       airTime,
			Synopsis:      nextEpisodeEntity.Synopsis,
			CreatedAt:     nextEpisodeEntity.CreatedAt.Format("2006-01-02 15:04:05"),
			UpdatedAt:     nextEpisodeEntity.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
	}

	// Convert numeric rating to string for GraphQL
	var ratingStr *string
	if animeEntity.Rating != nil {
		ratingString := fmt.Sprintf("%.1f", *animeEntity.Rating)
		ratingStr = &ratingString
	}

	return &model.Anime{
		ID:            animeEntity.ID,
		Anidbid:       animeEntity.AnidbID,
		Thetvdbid:     animeEntity.TheTVDBID,
		SourceWorkID:  animeEntity.SourceWorkID,
		Slug:          animeEntity.UrlSlug,
		Type:          recordTypeToString(animeEntity.Type),
		MalID:         animeEntity.MalID,
		TitleEn:       animeEntity.TitleEn,
		TitleJp:       animeEntity.TitleJp,
		TitleKanji:    animeEntity.TitleKanji,
		TitleRomaji:   animeEntity.TitleRomaji,
		TitleSynonyms: titleSynonyms,
		Description:   animeEntity.Synopsis,
		EpisodeCount:  animeEntity.Episodes,
		SeasonNumber:  animeEntity.SeasonNumber,
		Duration:      animeEntity.Duration,
		Studios:       studios,
		Rating:        ratingStr,
		AnimeStatus:   animeEntity.Status,
		ImageURL:      animeEntity.ImageURL,
		StartDate:     startDate,
		EndDate:       endDate,
		Broadcast:     animeEntity.Broadcast,
		Source:        animeEntity.Source,
		Licensors:     licensors,
		Ranking:       animeEntity.Ranking,
		CreatedAt:     animeEntity.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:     animeEntity.UpdatedAt.Format("2006-01-02 15:04:05"),
		NextEpisode:   nextEpisode,
	}, nil
}

// AnimeBySlug resolves the public URL form, /anime/<slug>.
//
// A slug nobody claims returns (nil, nil) rather than an error: the URL is
// simply wrong, which is a 404 for the caller to render, not a failure worth
// logging or alerting on. Any other database error is passed through.
func AnimeBySlug(ctx context.Context, animeService anime.AnimeServiceImpl, slug string) (*model.Anime, error) {
	tracer := tracing.GetTracer(ctx)
	ctx, span := tracer.Start(ctx, "AnimeBySlug",
		trace.WithAttributes(
			attribute.String("anime.slug", slug),
			attribute.String("resolver.name", "AnimeBySlug"),
		),
		tracing.GetEnvironmentAttribute(),
	)
	defer span.End()

	foundAnime, err := animeService.AnimeBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			span.SetAttributes(attribute.Bool("anime.found", false))
			return nil, nil
		}
		span.RecordError(err)
		return nil, err
	}

	return transformAnimeToGraphQL(*foundAnime)
}

// AnimeByIDBatched is AnimeByID for the entries of a list.
//
// Same result, but the fetch goes through the request's dataloader, so N
// sibling resolutions become one query instead of N. Used by UserAnime.anime,
// where the router hands this subgraph every entry of a watchlist at once.
//
// Falls back to AnimeByID when no loader is on the context -- a caller that
// skipped the middleware should be slow, not broken.
func AnimeByIDBatched(ctx context.Context, animeService anime.AnimeServiceImpl, id string) (*model.Anime, error) {
	l := loaders.For(ctx)
	if l == nil {
		return AnimeByID(ctx, animeService, id)
	}

	// The same selection check AnimeByID makes: episodes are a much wider join
	// and most callers do not ask for them.
	loader := l.AnimeByID
	if isEpisodesRequested(ExtractFieldSelection(ctx)) {
		loader = l.AnimeWithEpisodesByID
	}

	found, err := loader.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, nil
	}

	return transformAnimeToGraphQL(*found)
}

func AnimeByID(ctx context.Context, animeService anime.AnimeServiceImpl, id string) (*model.Anime, error) {
	// Start tracing span
	tracer := tracing.GetTracer(ctx)
	ctx, span := tracer.Start(ctx, "AnimeByID",
		trace.WithAttributes(
			attribute.String("anime.id", id),
			attribute.String("resolver.name", "AnimeByID"),
		),
		tracing.GetEnvironmentAttribute(),
	)
	defer span.End()

	startTime := time.Now()

	// Check if episodes are requested in the GraphQL query
	fieldSelection := ExtractFieldSelection(ctx)
	includeEpisodes := isEpisodesRequested(fieldSelection)

	var foundAnime *anime2.Anime
	var err error

	if includeEpisodes {
		// Use optimized query with episodes preloaded to avoid N+1 queries
		foundAnime, err = animeService.AnimeByIDWithEpisodes(ctx, id)
	} else {
		// Get anime without episodes - episodes will be loaded on-demand via resolver if needed
		foundAnime, err = animeService.AnimeByID(ctx, id)
	}

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"AnimeByID",
			metrics.Error,
		)
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	// Add available anime attributes to span
	if foundAnime.TitleEn != nil {
		span.SetAttributes(attribute.String("anime.title_en", *foundAnime.TitleEn))
	}
	if foundAnime.TitleRomaji != nil {
		span.SetAttributes(attribute.String("anime.title_romaji", *foundAnime.TitleRomaji))
	}
	span.SetAttributes(attribute.String("anime.id", foundAnime.ID))

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"AnimeByID",
		metrics.Success,
	)

	return transformAnimeToGraphQL(*foundAnime)
}

func TopRatedAnime(ctx context.Context, animeService anime.AnimeServiceImpl, limit *int) ([]*model.Anime, error) {
	startTime := time.Now()

	if limit == nil {
		l := 10
		limit = &l
	}

	// Check if episodes are requested in the GraphQL query
	fieldSelection := ExtractFieldSelection(ctx)
	includeEpisodes := isEpisodesRequested(fieldSelection)

	var foundAnime []*anime2.Anime
	var err error

	if includeEpisodes {
		// Use optimized query with episodes preloaded to avoid N+1 queries
		foundAnime, err = animeService.TopRatedAnimeWithEpisodes(ctx, *limit)
	} else {
		// Get anime without episodes - episodes will be loaded on-demand via resolver if needed
		foundAnime, err = animeService.TopRatedAnime(ctx, *limit)
	}

	if err != nil {
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"TopRatedAnime",
			metrics.Error,
		)
		return nil, err
	}

	var animes []*model.Anime
	for _, animeEntity := range foundAnime {
		anime, err := transformAnimeToGraphQL(*animeEntity)
		if err != nil {
			return nil, err
		}
		animes = append(animes, anime)
	}

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"TopRatedAnime",
		metrics.Success,
	)

	return animes, nil
}

func MostPopularAnime(ctx context.Context, animeService anime.AnimeServiceImpl, limit *int) ([]*model.Anime, error) {
	startTime := time.Now()

	if limit == nil {
		l := 10
		limit = &l
	}

	// Check if episodes are requested in the GraphQL query
	fieldSelection := ExtractFieldSelection(ctx)
	includeEpisodes := isEpisodesRequested(fieldSelection)

	var foundAnime []*anime2.Anime
	var err error

	if includeEpisodes {
		// Use optimized query with episodes preloaded to avoid N+1 queries
		foundAnime, err = animeService.MostPopularAnimeWithEpisodes(ctx, *limit)
	} else {
		// Get anime without episodes - episodes will be loaded on-demand via resolver if needed
		foundAnime, err = animeService.MostPopularAnime(ctx, *limit)
	}

	if err != nil {
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"MostPopularAnime",
			metrics.Error,
		)
		return nil, err
	}

	var animes []*model.Anime
	for _, animeEntity := range foundAnime {
		anime, err := transformAnimeToGraphQL(*animeEntity)
		if err != nil {
			return nil, err
		}
		animes = append(animes, anime)
	}

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"MostPopularAnime",
		metrics.Success,
	)

	return animes, nil
}

func NewestAnime(ctx context.Context, animeService anime.AnimeServiceImpl, limit *int) ([]*model.Anime, error) {
	startTime := time.Now()

	if limit == nil {
		l := 10
		limit = &l
	}

	// Check if episodes are requested in the GraphQL query
	fieldSelection := ExtractFieldSelection(ctx)
	includeEpisodes := isEpisodesRequested(fieldSelection)

	var foundAnime []*anime2.Anime
	var err error

	if includeEpisodes {
		// Use optimized query with episodes preloaded to avoid N+1 queries
		foundAnime, err = animeService.NewestAnimeWithEpisodes(ctx, *limit)
	} else if columns, ok := fieldSelection.PlainColumns(); ok {
		// Every requested field is a plain column (the sitemap's id, slug,
		// updatedAt, description, animeStatus): read just those.
		foundAnime, err = animeService.NewestAnimeColumns(ctx, *limit, columns)
	} else {
		// Get anime without episodes - episodes will be loaded on-demand via resolver if needed
		foundAnime, err = animeService.NewestAnime(ctx, *limit)
	}

	if err != nil {
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"NewestAnime",
			metrics.Error,
		)
		return nil, err
	}

	var animes []*model.Anime
	for _, animeEntity := range foundAnime {
		anime, err := transformAnimeToGraphQL(*animeEntity)
		if err != nil {
			return nil, err
		}
		animes = append(animes, anime)
	}

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"NewestAnime",
		metrics.Success,
	)

	return animes, nil
}

// CurrentlyAiring resolver with caching support
// Caches results based on input parameters and limit to improve performance
// Cache TTL is configured as half of episode TTL for optimal freshness
func CurrentlyAiring(ctx context.Context, animeService anime.AnimeServiceImpl, input *model.CurrentlyAiringInput, limit *int, cacheService CacheServiceInterface) ([]*model.Anime, error) {
	startTime := time.Now()

	// Default limit to 10 if not specified
	actualLimit := 10
	if limit != nil && *limit > 0 {
		actualLimit = *limit
	}

	// Build cache key based on input parameters
	var startDateStr, endDateStr string
	var daysInFuture int

	if input != nil {
		startDateStr = input.StartDate.Format("2006-01-02")
		if input.EndDate != nil {
			endDateStr = input.EndDate.Format("2006-01-02")
		}
		if input.DaysInFuture != nil {
			daysInFuture = *input.DaysInFuture
		}
	}

	cacheKey := cacheService.GetKeyBuilder().CurrentlyAiring(actualLimit, startDateStr, endDateStr, daysInFuture)

	// Try to get from cache first
	var cachedResult []*model.Anime
	err := cacheService.GetJSON(ctx, cacheKey, &cachedResult)
	if err == nil {
		// Cache hit - add metrics and return
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"CurrentlyAiring",
			"cache_hit",
		)
		return cachedResult, nil
	}

	var foundAnime []*anime2.Anime
	if input == nil {
		var err error
		foundAnime, err = animeService.AiringAnimeWithEpisodes(ctx, nil, nil, nil)
		if err != nil {
			metrics.GetAppMetrics().ResolverMetric(
				float64(time.Since(startTime).Milliseconds()),
				"CurrentlyAiring",
				metrics.Error,
			)
			return nil, err
		}
	} else {
		var err error
		startDate := &input.StartDate
		foundAnime, err = animeService.AiringAnimeWithEpisodes(ctx, startDate, input.EndDate, input.DaysInFuture)
		if err != nil {
			metrics.GetAppMetrics().ResolverMetric(
				float64(time.Since(startTime).Milliseconds()),
				"CurrentlyAiring",
				metrics.Error,
			)
			return nil, err
		}
	}

	// Add tracing for data transformation
	tracer := tracing.GetTracer(ctx)
	_, transformSpan := tracer.Start(ctx, "CurrentlyAiring.DataTransformation",
		trace.WithAttributes(
			attribute.Int("entities.count", len(foundAnime)),
			attribute.String("operation", "transform_to_graphql"),
		),
		trace.WithSpanKind(trace.SpanKindInternal),
		tracing.GetEnvironmentAttribute(),
	)
	defer transformSpan.End()

	var animes []*model.Anime
	for _, animeEntity := range foundAnime {
		anime, err := transformAnimeToGraphQL(*animeEntity)
		if err != nil {
			transformSpan.RecordError(err)
			transformSpan.SetStatus(codes.Error, err.Error())
			return nil, err
		}
		animes = append(animes, anime)
	}

	transformSpan.SetAttributes(attribute.Int("results.count", len(animes)))
	transformSpan.SetStatus(codes.Ok, "transformation completed")

	// Determine query date range for episode filtering
	var queryStartDate, queryEndDate *time.Time
	if input != nil {
		queryStartDate = &input.StartDate
		queryEndDate = input.EndDate
		if queryEndDate == nil && input.DaysInFuture != nil {
			endTime := input.StartDate.AddDate(0, 0, *input.DaysInFuture)
			queryEndDate = &endTime
		}
	}

	// Process currently airing data to find next episodes and sort by air time
	processedAnimes := services.ProcessCurrentlyAiring(animes, actualLimit, time.Now(), queryStartDate, queryEndDate)

	// Calculate optimal cache TTL based on when the next show ends
	cacheTTL := calculateOptimalCacheTTL(processedAnimes, cacheService.GetCurrentlyAiringTTL())

	// Cache the result asynchronously
	go func() {
		_ = cacheService.SetJSON(context.Background(), cacheKey, processedAnimes, cacheTTL)
	}()

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"CurrentlyAiring",
		metrics.Success,
	)

	return processedAnimes, nil
}

// calculateOptimalCacheTTL determines the optimal cache TTL based on when the next episode ends
func calculateOptimalCacheTTL(animes []*model.Anime, defaultTTL time.Duration) time.Duration {
	if len(animes) == 0 {
		return defaultTTL
	}

	currentTime := time.Now()
	var earliestEndTime *time.Time

	for _, anime := range animes {
		if anime.NextEpisode != nil && anime.NextEpisode.AirTime != nil {
			// Parse duration to get episode length (default 24 minutes for anime)
			durationMinutes := 24
			if anime.Duration != nil {
				if parsed := parseDurationString(*anime.Duration); parsed > 0 {
					durationMinutes = parsed
				}
			}

			// Calculate when this episode ends
			episodeEndTime := anime.NextEpisode.AirTime.Add(time.Duration(durationMinutes) * time.Minute)

			// Only consider episodes that end in the future
			if episodeEndTime.After(currentTime) {
				if earliestEndTime == nil || episodeEndTime.Before(*earliestEndTime) {
					earliestEndTime = &episodeEndTime
				}
			}
		}
	}

	// If we found an episode that ends in the future, cache until then
	if earliestEndTime != nil {
		ttl := earliestEndTime.Sub(currentTime)

		// Add a small buffer (30 seconds) to ensure cache expires after episode ends
		ttl += 30 * time.Second

		// Ensure TTL is reasonable (minimum 1 minute, maximum defaultTTL)
		if ttl < time.Minute {
			ttl = time.Minute
		}
		if ttl > defaultTTL {
			ttl = defaultTTL
		}

		return ttl
	}

	// If no suitable episode found, use default TTL
	return defaultTTL
}

// parseDurationString extracts minutes from duration string (e.g., "24 min per episode")
func parseDurationString(duration string) int {
	var minutes int
	if _, err := fmt.Sscanf(duration, "%d", &minutes); err != nil {
		return 0
	}
	return minutes
}

func DBSearchAnime(ctx context.Context, animeService anime.AnimeServiceImpl, query string, page int, limit int) ([]*model.Anime, error) {
	startTime := time.Now()

	// Use WithEpisodes version to preload episodes and avoid N+1 queries
	foundAnime, err := animeService.SearchedAnimeWithEpisodes(ctx, query, page, limit)
	if err != nil {
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"DBSearchAnime",
			metrics.Error,
		)
		return nil, err
	}

	var animes []*model.Anime
	for _, animeEntity := range foundAnime {
		anime, err := transformAnimeToGraphQL(*animeEntity)
		if err != nil {
			return nil, err
		}
		animes = append(animes, anime)
	}

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"DBSearchAnime",
		metrics.Success,
	)

	return animes, nil
}

// RelatedAnimeFor resolves Anime.relatedAnime from every signal we have.
//
// Two, currently. Sharing a TheTVDB series id means the same show -- a season,
// film or special. Sharing a source work means a separate adaptation of the
// same story: Fruits Basket in 2001 and 2019, Hunter x Hunter in 1999 and
// 2011. Those carry different series ids and usually a different cast, which
// is exactly why the first signal cannot reach them.
//
// Series matches are gathered first and win any tie. An anime can legitimately
// match both -- the seasons of one adaptation share a series id and a source
// work -- and "another entry in this series" is the more specific truth about
// such a pair than "a separate adaptation".
//
// A default limit rather than none, because the groups are not uniformly small
// -- the largest series in the catalogue holds 78 anime, and a Pokemon page
// returning all of them would be a wall of links and a much larger response
// than the caller expected.
// AnimeBySeriesID returns every anime sharing a TheTVDB series id, oldest
// first with undated entries last.
//
// The series page's query. It differs from the SAME_SERIES leg of
// RelatedAnimeFor in one way: that one leaves out the anime being viewed,
// because the page it decorates is already about it. A series page has no such
// subject, so nothing is left out -- which is why the exclusion is passed the
// empty string. Ids are uuids, so no row ever equals it, and the repository's
// `id <> ?` matches everything.
//
// A blank series id returns an empty list without touching the database. The
// repository guards this too, and for good reason -- '' = '' is true, so a
// blank id would otherwise match every unenriched anime in the catalogue --
// but a series page asking for nothing should not reach the database at all.
func AnimeBySeriesID(ctx context.Context, animeService anime.AnimeServiceImpl, seriesID string, limit *int) ([]*model.Anime, error) {
	startTime := time.Now()

	// A series is a handful of entries -- Re:ZERO, one of the longest, is 15.
	// The cap is here so a malformed id cannot ask for the whole table, not
	// because any real series approaches it.
	resultLimit := 100
	if limit != nil && *limit > 0 {
		resultLimit = *limit
	}

	if seriesID == "" {
		return []*model.Anime{}, nil
	}

	found, err := animeService.RelatedAnimeBySeriesID(ctx, seriesID, "", resultLimit)
	if err != nil {
		metrics.GetAppMetrics().ResolverMetric(
			float64(time.Since(startTime).Milliseconds()),
			"AnimeBySeriesID",
			metrics.Error,
		)
		return nil, err
	}

	animes := make([]*model.Anime, 0, len(found))
	for _, entity := range found {
		if entity == nil {
			continue
		}
		transformed, err := transformAnimeToGraphQL(*entity)
		if err != nil {
			return nil, err
		}
		animes = append(animes, transformed)
	}

	metrics.GetAppMetrics().ResolverMetric(
		float64(time.Since(startTime).Milliseconds()),
		"AnimeBySeriesID",
		metrics.Success,
	)

	return animes, nil
}

func RelatedAnimeFor(ctx context.Context, animeService anime.AnimeServiceImpl, obj *model.Anime, limit *int) ([]*model.RelatedAnime, error) {
	tracer := tracing.GetTracer(ctx)
	ctx, span := tracer.Start(ctx, "RelatedAnimeFor",
		trace.WithAttributes(
			attribute.String("anime.id", obj.ID),
			attribute.String("resolver.name", "RelatedAnimeFor"),
		),
		tracing.GetEnvironmentAttribute(),
	)
	defer span.End()

	resultLimit := 25
	if limit != nil && *limit > 0 {
		resultLimit = *limit
	}

	related := make([]*model.RelatedAnime, 0, resultLimit)
	// The anime itself is excluded by the queries, but it also guards against a
	// row pointing at its own work being counted twice.
	seen := map[string]bool{obj.ID: true}

	appendFound := func(found []*anime2.Anime, relation model.AnimeRelation) error {
		for _, entity := range found {
			if entity == nil || seen[entity.ID] {
				continue
			}
			if len(related) >= resultLimit {
				return nil
			}
			transformed, err := transformAnimeToGraphQL(*entity)
			if err != nil {
				span.RecordError(err)
				return err
			}
			seen[entity.ID] = true
			// Carried per entry rather than per list: the two signals return
			// different kinds from the same call.
			related = append(related, &model.RelatedAnime{
				Anime:    transformed,
				Relation: relation,
			})
		}
		return nil
	}

	// No series id means nothing to group on. Not an error: most of the
	// catalogue has never been enriched with one.
	hasSeries := obj.Thetvdbid != nil && *obj.Thetvdbid != ""
	if hasSeries {
		found, err := animeService.RelatedAnimeBySeriesID(ctx, *obj.Thetvdbid, obj.ID, resultLimit)
		if err != nil {
			span.RecordError(err)
			return nil, err
		}
		if err := appendFound(found, model.AnimeRelationSameSeries); err != nil {
			return nil, err
		}
	}
	span.SetAttributes(attribute.Bool("anime.has_series_id", hasSeries))

	hasWork := obj.SourceWorkID != nil && *obj.SourceWorkID != ""
	if hasWork && len(related) < resultLimit {
		found, err := animeService.RelatedAnimeBySourceWorkID(ctx, *obj.SourceWorkID, obj.ID, resultLimit)
		if err != nil {
			span.RecordError(err)
			return nil, err
		}
		if err := appendFound(found, model.AnimeRelationSharedSource); err != nil {
			return nil, err
		}
	}
	span.SetAttributes(attribute.Bool("anime.has_source_work", hasWork))

	span.SetAttributes(attribute.Int("anime.related_count", len(related)))
	return related, nil
}
