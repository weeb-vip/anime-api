package graph

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weeb-vip/anime-api/graph/generated"
	animerepo "github.com/weeb-vip/anime-api/internal/db/repositories/anime"
	animeEpisode "github.com/weeb-vip/anime-api/internal/db/repositories/anime_episode"
	"github.com/weeb-vip/anime-api/internal/directives"
	"github.com/weeb-vip/anime-api/internal/services/anime"
)

// newestStub records which NewestAnime variant the resolver chose and with what.
type newestStub struct {
	anime.AnimeServiceImpl
	rows []*animerepo.Anime

	called  string
	limit   int
	columns []string
}

func (s *newestStub) NewestAnime(_ context.Context, limit int) ([]*animerepo.Anime, error) {
	s.called, s.limit = "NewestAnime", limit
	return s.rows, nil
}

func (s *newestStub) NewestAnimeColumns(_ context.Context, limit int, columns []string) ([]*animerepo.Anime, error) {
	s.called, s.limit, s.columns = "NewestAnimeColumns", limit, columns
	return s.rows, nil
}

func (s *newestStub) NewestAnimeWithEpisodes(_ context.Context, limit int) ([]*animerepo.Anime, error) {
	s.called, s.limit = "NewestAnimeWithEpisodes", limit
	return s.rows, nil
}

func execute(t *testing.T, svc anime.AnimeServiceImpl, query string, variables map[string]any) map[string]any {
	t.Helper()
	srv := handler.NewDefaultServer(generated.NewExecutableSchema(generated.Config{
		Resolvers:  &Resolver{AnimeService: svc},
		Directives: directives.GetDirectives(),
	}))
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.Nil(t, out["errors"], "graphql errors: %v", out["errors"])
	return out["data"].(map[string]any)
}

func sitemapRow() *animerepo.Anime {
	updated := time.Date(2026, 12, 1, 4, 25, 32, 0, time.UTC)
	return &animerepo.Anime{
		ID:        "a1",
		UrlSlug:   strPtr("cowboy-bebop"),
		Synopsis:  strPtr("Bounty hunters in space."),
		Status:    strPtr("Finished Airing"),
		UpdatedAt: updated,
	}
}

// The weeb-frontend sitemap's query, verbatim.
const sitemapQuery = `query SitemapAnime($limit: Int!) {
  newestAnime(limit: $limit) { id slug updatedAt description animeStatus }
}`

func TestNewestAnime_SitemapReadsOnlyTheColumnsItSelects(t *testing.T) {
	svc := &newestStub{rows: []*animerepo.Anime{sitemapRow()}}

	data := execute(t, svc, sitemapQuery, map[string]any{"limit": 100000})

	assert.Equal(t, "NewestAnimeColumns", svc.called)
	assert.Equal(t, 100000, svc.limit)
	assert.Equal(t, []string{"id", "url_slug", "synopsis", "status", "updated_at"}, svc.columns)

	got := data["newestAnime"].([]any)[0].(map[string]any)
	assert.Equal(t, map[string]any{
		"id":          "a1",
		"slug":        "cowboy-bebop",
		"updatedAt":   "2026-12-01 04:25:32",
		"description": "Bounty hunters in space.",
		"animeStatus": "Finished Airing",
	}, got)
}

func TestNewestAnime_FragmentsAndTypenameStillProject(t *testing.T) {
	svc := &newestStub{rows: []*animerepo.Anime{sitemapRow()}}

	execute(t, svc, `query { newestAnime(limit: 5) { __typename ...F } } fragment F on Anime { id slug }`, nil)

	assert.Equal(t, "NewestAnimeColumns", svc.called)
	assert.Equal(t, []string{"id", "url_slug"}, svc.columns)
}

func TestNewestAnime_AFieldResolverGetsWholeRows(t *testing.T) {
	svc := &newestStub{rows: []*animerepo.Anime{sitemapRow()}}

	execute(t, svc, `query { newestAnime(limit: 5) { id slug streamingPlatforms { name } } }`, nil)

	assert.Equal(t, "NewestAnime", svc.called)
	assert.Nil(t, svc.columns)
}

func TestNewestAnime_EpisodesStillPreload(t *testing.T) {
	row := sitemapRow()
	row.AnimeEpisodes = []*animeEpisode.AnimeEpisode{} // what the preload leaves for a show with none
	svc := &newestStub{rows: []*animerepo.Anime{row}}

	execute(t, svc, `query { newestAnime(limit: 5) { id episodes { id } } }`, nil)

	assert.Equal(t, "NewestAnimeWithEpisodes", svc.called)
}
