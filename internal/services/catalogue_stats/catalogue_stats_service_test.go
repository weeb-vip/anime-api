package catalogue_stats

import (
	"context"
	"errors"
	"testing"
	"time"

	repo "github.com/weeb-vip/anime-api/internal/db/repositories/catalogue_stats"
)

type fakeRepo struct {
	since time.Time
	out   *repo.CatalogueCounts
	err   error
}

func (f *fakeRepo) Counts(_ context.Context, since time.Time) (*repo.CatalogueCounts, error) {
	f.since = since
	return f.out, f.err
}

func TestCountsWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		days int
		want time.Duration
	}{
		{7, 7 * 24 * time.Hour},
		{1, 24 * time.Hour},
		{0, DefaultDays * 24 * time.Hour},
		{-3, DefaultDays * 24 * time.Hour},
		{365, MaxDays * 24 * time.Hour},
	} {
		f := &fakeRepo{out: &repo.CatalogueCounts{Anime: 3}}
		svc := &CatalogueStatsService{Repository: f, Now: func() time.Time { return now }}

		got, err := svc.Counts(context.Background(), tc.days)
		if err != nil {
			t.Fatalf("days %d: %v", tc.days, err)
		}
		if got.Anime != 3 {
			t.Errorf("days %d: counts not passed through: %+v", tc.days, got)
		}
		if want := now.Add(-tc.want); !f.since.Equal(want) {
			t.Errorf("days %d: since = %s, want %s", tc.days, f.since, want)
		}
	}
}

func TestCountsError(t *testing.T) {
	svc := NewCatalogueStatsService(&fakeRepo{err: errors.New("db down")})
	if _, err := svc.Counts(context.Background(), 7); err == nil {
		t.Fatal("expected the repository error")
	}
}
