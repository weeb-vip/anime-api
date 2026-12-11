package loaders

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	streamingrepo "github.com/weeb-vip/anime-api/internal/db/repositories/anime_streaming_platform"
)

type fakeTags struct {
	calls atomic.Int32
	mu    sync.Mutex
	asked [][]string
	data  map[string][]string
	err   error
}

func (f *fakeTags) GetTagNamesForAnimeIDs(_ context.Context, ids []string) (map[string][]string, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.asked = append(f.asked, append([]string(nil), ids...))
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := map[string][]string{}
	for _, id := range ids {
		if v, ok := f.data[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

type fakeStreaming struct {
	calls atomic.Int32
	data  map[string][]streamingrepo.AnimeStreamingPlatform
}

func (f *fakeStreaming) FindByAnimeIDs(_ context.Context, ids []string) (map[string][]streamingrepo.AnimeStreamingPlatform, error) {
	f.calls.Add(1)
	out := map[string][]streamingrepo.AnimeStreamingPlatform{}
	for _, id := range ids {
		if v, ok := f.data[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

// loadAll resolves every id concurrently, the way gqlgen resolves the
// entries of a list, and returns the results in id order.
func loadAll[V any](t *testing.T, ids []string, load func(context.Context, string) (V, error)) ([]V, []error) {
	t.Helper()
	out := make([]V, len(ids))
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			out[i], errs[i] = load(context.Background(), id)
		}(i, id)
	}
	wg.Wait()
	return out, errs
}

func TestTagNamesByAnimeID_OneQueryForTheWholeList(t *testing.T) {
	tags := &fakeTags{data: map[string][]string{
		"a": {"Action", "Drama"},
		"b": {"Comedy"},
	}}
	l := NewLoaders(nil, Batchers{Tags: tags})
	require.NotNil(t, l.TagNamesByAnimeID)

	ids := []string{"a", "b", "c", "a"}
	got, errs := loadAll(t, ids, l.TagNamesByAnimeID.Load)

	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), tags.calls.Load(), "every sibling should share one batch")
	assert.Equal(t, []string{"Action", "Drama"}, got[0])
	assert.Equal(t, []string{"Comedy"}, got[1])
	assert.Empty(t, got[2], "an anime with no tags is an empty list, not an error")
	assert.Equal(t, got[0], got[3], "a repeated id gets the same answer")

	asked := append([]string(nil), tags.asked[0]...)
	sort.Strings(asked)
	assert.Equal(t, []string{"a", "b", "c"}, asked, "ids are deduplicated before the query")
}

func TestTagNamesByAnimeID_ErrorReachesEveryEntry(t *testing.T) {
	boom := errors.New("db down")
	l := NewLoaders(nil, Batchers{Tags: &fakeTags{err: boom}})

	_, errs := loadAll(t, []string{"a", "b"}, l.TagNamesByAnimeID.Load)

	for _, err := range errs {
		assert.ErrorIs(t, err, boom)
	}
}

func TestStreamingPlatformsByAnimeID_OneQueryForTheWholeList(t *testing.T) {
	crunchyroll := streamingrepo.AnimeStreamingPlatform{AnimeID: "a", Platform: "crunchyroll", URL: "https://example.test/a"}
	streaming := &fakeStreaming{data: map[string][]streamingrepo.AnimeStreamingPlatform{"a": {crunchyroll}}}
	l := NewLoaders(nil, Batchers{StreamingPlatforms: streaming})
	require.NotNil(t, l.StreamingPlatformsByAnimeID)

	got, errs := loadAll(t, []string{"a", "b"}, l.StreamingPlatformsByAnimeID.Load)

	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), streaming.calls.Load())
	assert.Equal(t, []streamingrepo.AnimeStreamingPlatform{crunchyroll}, got[0])
	assert.Empty(t, got[1])
}

func TestNewLoaders_WithoutBatchersLeavesFieldLoadersNil(t *testing.T) {
	l := NewLoaders(nil, Batchers{})

	assert.Nil(t, l.TagNamesByAnimeID)
	assert.Nil(t, l.StreamingPlatformsByAnimeID)
	assert.NotNil(t, l.AnimeByID)
}
