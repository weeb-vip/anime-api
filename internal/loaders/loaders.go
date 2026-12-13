// Package loaders batches the per-object fetches that a list of entities would
// otherwise issue one at a time.
//
// The case this exists for: UserAnime.anime. A watchlist comes from
// list-service, and the router asks this subgraph to resolve `anime` on every
// entry it returned. gqlgen resolves those concurrently but independently, so
// each one ran its own AnimeByID -- a page of 24 entries meant 24 database
// round trips, and the profile dashboard's thousand-entry lists meant a
// thousand. Anime.episodes had already been given a targeted N+1 guard for the
// seasonal query; this is the same disease on the watchlist path.
//
// AnimeByIDs and AnimeByIDsWithEpisodes were already written for exactly this
// and had no callers. All that was missing was something to gather the ids.
package loaders

import (
	"context"
	"net/http"
	"time"

	"github.com/vikstrous/dataloadgen"

	animerepo "github.com/weeb-vip/anime-api/internal/db/repositories/anime"
	streamingrepo "github.com/weeb-vip/anime-api/internal/db/repositories/anime_streaming_platform"
	tagdetailrepo "github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
	animeservice "github.com/weeb-vip/anime-api/internal/services/anime"
)

type ctxKey string

const loadersKey ctxKey = "dataloaders"

// Loaders is one set per request. A loader caches within its own lifetime, so
// it must not outlive the request that created it -- two viewers would
// otherwise share a cached anime, and a long-lived loader would never see a
// row change.
type Loaders struct {
	// AnimeByID resolves without episodes.
	AnimeByID *dataloadgen.Loader[string, *animerepo.Anime]
	// AnimeWithEpisodesByID resolves with episodes preloaded, for callers whose
	// selection set asks for them. Kept separate rather than always preloading:
	// the join is far wider, and most callers do not want it.
	AnimeWithEpisodesByID *dataloadgen.Loader[string, *animerepo.Anime]

	// TagNamesByAnimeID and StreamingPlatformsByAnimeID serve Anime.tags and
	// Anime.streamingPlatforms. Every list query (airing, seasonal, top rated)
	// asks for them on each entry, and one query per entry meant 25 airing
	// shows issued 50 queries at once. They queued for pool connections, so
	// each took ~60ms instead of ~10ms and together made up ~110ms of a 130ms
	// request. Nil when the request was built without the repository, in which
	// case the resolver queries per entry as before.
	TagNamesByAnimeID           *dataloadgen.Loader[string, []string]
	StreamingPlatformsByAnimeID *dataloadgen.Loader[string, []streamingrepo.AnimeStreamingPlatform]

	// TagDetailsByAnimeID and TagDetailsByWorkID serve tagDetails on Anime and
	// Work, and Work.tags, for the same reason: list queries ask for them on
	// every entry. Each loads every tag, spoilers included, so one batch
	// answers both values of includeSpoilers; the resolver filters. Nil when
	// the request was built without the repository.
	TagDetailsByAnimeID *dataloadgen.Loader[string, []tagdetailrepo.TagDetail]
	TagDetailsByWorkID  *dataloadgen.Loader[string, []tagdetailrepo.TagDetail]
}

// TagNamesBatcher is the part of the tag repository the tags loader needs.
type TagNamesBatcher interface {
	GetTagNamesForAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]string, error)
}

// StreamingPlatformsBatcher is the part of the streaming platform repository
// the streaming platforms loader needs.
type StreamingPlatformsBatcher interface {
	FindByAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]streamingrepo.AnimeStreamingPlatform, error)
}

// TagDetailsBatcher is the part of the tag detail repository the tagDetails
// loaders need.
type TagDetailsBatcher interface {
	TagDetailsForAnimeIDs(ctx context.Context, animeIDs []string) (map[string][]tagdetailrepo.TagDetail, error)
	TagDetailsForWorkIDs(ctx context.Context, workIDs []string) (map[string][]tagdetailrepo.TagDetail, error)
}

// Batchers are the optional per-field loaders' data sources. A nil field
// leaves that loader nil.
type Batchers struct {
	Tags               TagNamesBatcher
	StreamingPlatforms StreamingPlatformsBatcher
	TagDetails         TagDetailsBatcher
}

// fromMap reshapes a keyed result into one slot per requested key, in order.
// A key with no rows gets the zero value: an anime with no tags has an empty
// list, not an error.
func fromMap[V any](ids []string, found map[string]V, err error) ([]V, []error) {
	out := make([]V, len(ids))
	if err != nil {
		errs := make([]error, len(ids))
		for i := range errs {
			errs[i] = err
		}

		return out, errs
	}

	for i, id := range ids {
		out[i] = found[id]
	}

	return out, nil
}

// byID reshapes a repository result into the order dataloadgen expects: one
// slot per requested key, in the order asked, nil where the row is missing.
func byID(ids []string, found []*animerepo.Anime, err error) ([]*animerepo.Anime, []error) {
	if err != nil {
		errs := make([]error, len(ids))
		for i := range errs {
			errs[i] = err
		}

		return make([]*animerepo.Anime, len(ids)), errs
	}

	index := make(map[string]*animerepo.Anime, len(found))
	for _, a := range found {
		if a != nil {
			index[a.ID] = a
		}
	}

	out := make([]*animerepo.Anime, len(ids))
	for i, id := range ids {
		// A missing id is a nil result, not an error: the field is nullable and
		// an entry pointing at a deleted anime should render as absent rather
		// than fail the whole query.
		out[i] = index[id]
	}

	return out, nil
}

// NewLoaders builds a request-scoped set.
func NewLoaders(animeService animeservice.AnimeServiceImpl, batchers Batchers) *Loaders {
	// 1ms is long enough to collect every sibling in a list -- gqlgen dispatches
	// them together -- and short enough to be invisible next to the query it
	// replaces.
	const wait = time.Millisecond

	loaders := &Loaders{
		AnimeByID: dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([]*animerepo.Anime, []error) {
				found, err := animeService.AnimeByIDs(ctx, ids)

				return byID(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		),
		AnimeWithEpisodesByID: dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([]*animerepo.Anime, []error) {
				found, err := animeService.AnimeByIDsWithEpisodes(ctx, ids)

				return byID(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		),
	}

	if batchers.Tags != nil {
		loaders.TagNamesByAnimeID = dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([][]string, []error) {
				found, err := batchers.Tags.GetTagNamesForAnimeIDs(ctx, ids)

				return fromMap(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		)
	}

	if batchers.StreamingPlatforms != nil {
		loaders.StreamingPlatformsByAnimeID = dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([][]streamingrepo.AnimeStreamingPlatform, []error) {
				found, err := batchers.StreamingPlatforms.FindByAnimeIDs(ctx, ids)

				return fromMap(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		)
	}

	if batchers.TagDetails != nil {
		loaders.TagDetailsByAnimeID = dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([][]tagdetailrepo.TagDetail, []error) {
				found, err := batchers.TagDetails.TagDetailsForAnimeIDs(ctx, ids)

				return fromMap(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		)
		loaders.TagDetailsByWorkID = dataloadgen.NewLoader(
			func(ctx context.Context, ids []string) ([][]tagdetailrepo.TagDetail, []error) {
				found, err := batchers.TagDetails.TagDetailsForWorkIDs(ctx, ids)

				return fromMap(ids, found, err)
			},
			dataloadgen.WithWait(wait),
		)
	}

	return loaders
}

// Middleware attaches a fresh set of loaders to every request.
func Middleware(animeService animeservice.AnimeServiceImpl, batchers Batchers, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), loadersKey, NewLoaders(animeService, batchers))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// WithLoaders attaches a set to ctx, for tests and callers outside Middleware.
func WithLoaders(ctx context.Context, l *Loaders) context.Context {
	return context.WithValue(ctx, loadersKey, l)
}

// For returns the request's loaders, or nil when the caller reached a resolver
// without passing through Middleware. Callers fall back to the unbatched path
// rather than panicking, so a route that forgets the middleware is slow rather
// than broken.
func For(ctx context.Context) *Loaders {
	loaders, _ := ctx.Value(loadersKey).(*Loaders)

	return loaders
}
