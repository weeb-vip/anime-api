package graph

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weeb-vip/anime-api/graph/model"
	"github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
	"github.com/weeb-vip/anime-api/internal/loaders"
)

// Already in the repository's order: strongest first.
var sampleTags = []tag_detail.TagDetail{
	{MediaID: "m-1", Slug: strPtr("isekai"), Name: "Isekai", Category: strPtr("theme"), Score: 0.9},
	{MediaID: "m-1", Slug: strPtr("time-travel"), Name: "Time Travel", Category: strPtr("theme"), Score: 0.6, IsSpoiler: true},
	// A name-only tag from anime.genres: no slug, no category.
	{MediaID: "m-1", Name: "Action", Score: 0.5},
	{MediaID: "m-1", Slug: strPtr("hentai"), Name: "Hentai", Category: strPtr("content"), IsAdult: true, Score: 0.3},
}

type fakeTagDetailRepo struct {
	anime map[string][]tag_detail.TagDetail
	work  map[string][]tag_detail.TagDetail
	err   error
}

func (f *fakeTagDetailRepo) TagDetailsForAnimeIDs(_ context.Context, ids []string) (map[string][]tag_detail.TagDetail, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := map[string][]tag_detail.TagDetail{}
	for _, id := range ids {
		out[id] = f.anime[id]
	}
	return out, nil
}

func (f *fakeTagDetailRepo) TagDetailsForWorkIDs(_ context.Context, ids []string) (map[string][]tag_detail.TagDetail, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := map[string][]tag_detail.TagDetail{}
	for _, id := range ids {
		out[id] = f.work[id]
	}
	return out, nil
}

func names(tags []*model.TagDetail) []string {
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = t.Name
	}
	return out
}

func TestAnimeResolver_TagDetails_HidesSpoilersByDefault(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{anime: map[string][]tag_detail.TagDetail{"m-1": sampleTags}}}

	got, err := r.Anime().TagDetails(context.Background(), &model.Anime{ID: "m-1"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Action", "Hentai"}, names(got))

	off := false
	got, err = r.Anime().TagDetails(context.Background(), &model.Anime{ID: "m-1"}, &off)
	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Action", "Hentai"}, names(got))
}

func TestAnimeResolver_TagDetails_IncludeSpoilers(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{anime: map[string][]tag_detail.TagDetail{"m-1": sampleTags}}}
	on := true

	got, err := r.Anime().TagDetails(context.Background(), &model.Anime{ID: "m-1"}, &on)

	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Time Travel", "Action", "Hentai"}, names(got))
	assert.True(t, got[1].IsSpoiler)
}

func TestAnimeResolver_TagDetails_MapsEveryField(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{anime: map[string][]tag_detail.TagDetail{"m-1": sampleTags}}}

	got, err := r.Anime().TagDetails(context.Background(), &model.Anime{ID: "m-1"}, nil)
	require.NoError(t, err)

	require.NotNil(t, got[0].Slug)
	assert.Equal(t, "isekai", *got[0].Slug)
	assert.Equal(t, "theme", *got[0].Category)
	// Exactly 0.9, not the float32 widened: see TagDetail.Score64.
	assert.Equal(t, 0.9, got[0].Score)
	assert.False(t, got[0].IsAdult)

	// Name-only tags keep null slug and category rather than inventing them.
	assert.Nil(t, got[1].Slug)
	assert.Nil(t, got[1].Category)

	assert.True(t, got[2].IsAdult)
}

func TestAnimeResolver_TagDetails_EmptyIsNotNil(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{}}

	got, err := r.Anime().TagDetails(context.Background(), &model.Anime{ID: "none"}, nil)

	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestAnimeResolver_TagDetails_UsesRequestLoader(t *testing.T) {
	ctx := loaders.WithLoaders(context.Background(), loaders.NewLoaders(nil, loaders.Batchers{
		TagDetails: &fakeTagDetailRepo{anime: map[string][]tag_detail.TagDetail{"m-1": sampleTags}},
	}))
	// The per-anime path would fail, proving the loader answered.
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{err: errors.New("per-anime query used instead of the loader")}}

	got, err := r.Anime().TagDetails(ctx, &model.Anime{ID: "m-1"}, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Action", "Hentai"}, names(got))
}

func TestAnimeResolver_TagDetails_PropagatesErrors(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{err: errors.New("boom")}}

	_, err := r.Anime().TagDetails(context.Background(), &model.Anime{ID: "m-1"}, nil)

	assert.Error(t, err)
}

func TestWorkResolver_TagDetails(t *testing.T) {
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{work: map[string][]tag_detail.TagDetail{"m-1": sampleTags}}}
	on := true

	hidden, err := r.Work().TagDetails(context.Background(), &model.Work{ID: "m-1"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Action", "Hentai"}, names(hidden))

	all, err := r.Work().TagDetails(context.Background(), &model.Work{ID: "m-1"}, &on)
	require.NoError(t, err)
	assert.Len(t, all, 4)
}

func TestWorkResolver_Tags_NamesInScoreOrder(t *testing.T) {
	// Work.tags matches Anime.tags: every name, spoilers included.
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{work: map[string][]tag_detail.TagDetail{"m-1": sampleTags}}}

	got, err := r.Work().Tags(context.Background(), &model.Work{ID: "m-1"})

	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai", "Time Travel", "Action", "Hentai"}, got)
}

func TestWorkResolver_Tags_UsesRequestLoader(t *testing.T) {
	ctx := loaders.WithLoaders(context.Background(), loaders.NewLoaders(nil, loaders.Batchers{
		TagDetails: &fakeTagDetailRepo{work: map[string][]tag_detail.TagDetail{"w-1": sampleTags[:1]}},
	}))
	r := &Resolver{TagDetailRepository: &fakeTagDetailRepo{err: errors.New("per-work query used instead of the loader")}}

	got, err := r.Work().Tags(ctx, &model.Work{ID: "w-1"})

	require.NoError(t, err)
	assert.Equal(t, []string{"Isekai"}, got)
}
