package loaders

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tagdetailrepo "github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
)

type fakeTagDetails struct {
	animeCalls atomic.Int32
	workCalls  atomic.Int32
	mu         sync.Mutex
	askedAnime [][]string
	anime      map[string][]tagdetailrepo.TagDetail
	work       map[string][]tagdetailrepo.TagDetail
}

func pick(data map[string][]tagdetailrepo.TagDetail, ids []string) map[string][]tagdetailrepo.TagDetail {
	out := map[string][]tagdetailrepo.TagDetail{}
	for _, id := range ids {
		if v, ok := data[id]; ok {
			out[id] = v
		}
	}

	return out
}

func (f *fakeTagDetails) TagDetailsForAnimeIDs(_ context.Context, ids []string) (map[string][]tagdetailrepo.TagDetail, error) {
	f.animeCalls.Add(1)
	f.mu.Lock()
	f.askedAnime = append(f.askedAnime, append([]string(nil), ids...))
	f.mu.Unlock()

	return pick(f.anime, ids), nil
}

func (f *fakeTagDetails) TagDetailsForWorkIDs(_ context.Context, ids []string) (map[string][]tagdetailrepo.TagDetail, error) {
	f.workCalls.Add(1)

	return pick(f.work, ids), nil
}

func TestTagDetailsByAnimeID_OneQueryForTheWholeList(t *testing.T) {
	details := &fakeTagDetails{anime: map[string][]tagdetailrepo.TagDetail{
		"a": {{MediaID: "a", Name: "Action", Score: 1}},
		"b": {{MediaID: "b", Name: "Isekai", Score: 0.8}, {MediaID: "b", Name: "Twist", Score: 0.4, IsSpoiler: true}},
	}}
	l := NewLoaders(nil, Batchers{TagDetails: details})
	require.NotNil(t, l.TagDetailsByAnimeID)

	ids := []string{"a", "b", "c"}
	got, errs := loadAll(t, ids, l.TagDetailsByAnimeID.Load)

	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), details.animeCalls.Load())
	asked := details.askedAnime[0]
	sort.Strings(asked)
	assert.Equal(t, ids, asked)

	assert.Len(t, got[0], 1)
	// The loader hands back spoilers too; filtering is the resolver's, so one
	// batch can serve includeSpoilers true and false alike.
	assert.Len(t, got[1], 2)
	// An anime with no tags is an empty list, not an error.
	assert.Empty(t, got[2])
}

func TestTagDetailsByWorkID_UsesTheWorkQuery(t *testing.T) {
	details := &fakeTagDetails{work: map[string][]tagdetailrepo.TagDetail{
		"w": {{MediaID: "w", Name: "Romance", Score: 1}},
	}}
	l := NewLoaders(nil, Batchers{TagDetails: details})
	require.NotNil(t, l.TagDetailsByWorkID)

	got, errs := loadAll(t, []string{"w", "x"}, l.TagDetailsByWorkID.Load)

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, int32(1), details.workCalls.Load())
	assert.Equal(t, int32(0), details.animeCalls.Load())
	assert.Equal(t, "Romance", got[0][0].Name)
	assert.Empty(t, got[1])
}

func TestTagDetailsLoaders_NilWithoutBatcher(t *testing.T) {
	l := NewLoaders(nil, Batchers{})

	assert.Nil(t, l.TagDetailsByAnimeID)
	assert.Nil(t, l.TagDetailsByWorkID)
}
