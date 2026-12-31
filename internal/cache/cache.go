package cache

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/weeb-vip/anime-api/config"
)

// Cache defines the interface for caching operations
type Cache interface {
	// Get retrieves a value from cache
	Get(ctx context.Context, key string) ([]byte, error)

	// Set stores a value in cache with TTL
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error

	// Delete removes a value from cache
	Delete(ctx context.Context, key string) error

	// DeletePattern removes all keys matching a pattern
	DeletePattern(ctx context.Context, pattern string) error

	// Exists checks if a key exists in cache
	Exists(ctx context.Context, key string) (bool, error)

	// SetNX sets a value only if the key doesn't exist (for locking)
	SetNX(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error)

	// Close closes the cache connection
	Close() error
}

// CacheKeyBuilder helps build consistent cache keys
type CacheKeyBuilder struct {
	prefix string
}

// NewCacheKeyBuilder creates a new cache key builder
func NewCacheKeyBuilder(prefix string) *CacheKeyBuilder {
	return &CacheKeyBuilder{prefix: prefix}
}

// AnimeByID builds cache key for anime by ID
func (c *CacheKeyBuilder) AnimeByID(id string) string {
	return c.prefix + ":anime:id:" + id
}

// AnimeBySlug builds cache key for anime by public URL slug.
//
// Keyed separately from AnimeByID rather than resolving slug->id first: the
// slug is what the page request carries, so caching on it avoids a lookup
// per request, and an anime's slug is as stable as its id.
func (c *CacheKeyBuilder) AnimeBySlug(slug string) string {
	return c.prefix + ":anime:slug:" + slug
}

// AnimeWithEpisodesByID builds cache key for anime with episodes by ID
func (c *CacheKeyBuilder) AnimeWithEpisodesByID(id string) string {
	return c.prefix + ":anime:id:" + id + ":with-episodes"
}

// AnimeBySeasonPattern builds cache key pattern for anime by season
func (c *CacheKeyBuilder) AnimeBySeasonPattern(season string) string {
	return c.prefix + ":anime:season:" + season + ":*"
}

// AnimeBySeasonWithFields builds cache key for anime by season with specific
// fields. limit is part of the key whenever it is positive: the stored list is
// the database answer *after* its LIMIT, so a key without it handed the first
// caller's page size to everyone. A default-limit (10) request would fill the
// entry and the season page, asking for 500, got 10 back until it expired.
// limit <= 0 means the list was not cut and keeps the old key.
func (c *CacheKeyBuilder) AnimeBySeasonWithFields(season string, fields []string, limit int) string {
	suffix := ""
	if limit > 0 {
		suffix = ":limit:" + strconv.Itoa(limit)
	}
	if len(fields) == 0 {
		return c.prefix + ":anime:season:" + season + ":all" + suffix
	}

	// Callers build fields from a map, and Go randomises map order, so the
	// same selection arrives in a different order on each request. Unsorted,
	// every request wrote a new key and read a key nobody had written: the
	// seasonal cache missed nearly every time. Sorted copy, so the caller's
	// slice is left alone.
	sorted := append([]string(nil), fields...)
	sort.Strings(sorted)

	key := c.prefix + ":anime:season:" + season + ":fields:"
	for i, field := range sorted {
		if i > 0 {
			key += ","
		}
		key += field
	}
	return key + suffix
}

// EpisodesByAnimeID builds cache key for episodes by anime ID
func (c *CacheKeyBuilder) EpisodesByAnimeID(animeID string) string {
	return c.prefix + ":episodes:anime:" + animeID
}

// EpisodeByID builds cache key for episode by ID
func (c *CacheKeyBuilder) EpisodeByID(id string) string {
	return c.prefix + ":episode:id:" + id
}

// AnimePattern builds pattern for all anime cache keys
func (c *CacheKeyBuilder) AnimePattern() string {
	return c.prefix + ":anime:*"
}

// EpisodePattern builds pattern for all episode cache keys
func (c *CacheKeyBuilder) EpisodePattern() string {
	return c.prefix + ":episode*"
}

// AnimeByIDPattern builds pattern for anime invalidation by ID
func (c *CacheKeyBuilder) AnimeByIDPattern(animeID string) string {
	return c.prefix + ":*anime*:" + animeID + "*"
}

// CurrentlyAiring builds cache key for currently airing anime
func (c *CacheKeyBuilder) CurrentlyAiring(limit int, startDate, endDate string, daysInFuture int) string {
	key := c.prefix + ":currently-airing"
	if limit > 0 {
		key += ":limit:" + fmt.Sprintf("%d", limit)
	}
	if startDate != "" {
		key += ":start:" + startDate
	}
	if endDate != "" {
		key += ":end:" + endDate
	}
	if daysInFuture > 0 {
		key += ":days:" + fmt.Sprintf("%d", daysInFuture)
	}
	return key
}

// CurrentlyAiringPattern builds pattern for all currently airing cache keys
func (c *CacheKeyBuilder) CurrentlyAiringPattern() string {
	return c.prefix + ":currently-airing*"
}

// TTL helper functions that use configuration values
func GetAnimeDataTTL(cfg config.RedisConfig) time.Duration {
	return time.Duration(cfg.AnimeDataTTLMinutes) * time.Minute
}

func GetEpisodeTTL(cfg config.RedisConfig) time.Duration {
	return time.Duration(cfg.EpisodeTTLMinutes) * time.Minute
}

func GetSeasonTTL(cfg config.RedisConfig) time.Duration {
	return time.Duration(cfg.SeasonTTLMinutes) * time.Minute
}

func GetLockTTL(cfg config.RedisConfig) time.Duration {
	return time.Duration(cfg.LockTTLSeconds) * time.Second
}

func GetCurrentlyAiringTTL(cfg config.RedisConfig) time.Duration {
	// Use episode TTL as base since currently airing is episode-based
	// But shorter since the data changes more frequently
	return time.Duration(cfg.EpisodeTTLMinutes/2) * time.Minute
}
