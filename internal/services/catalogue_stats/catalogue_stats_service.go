package catalogue_stats

import (
	"context"
	"time"

	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"

	repo "github.com/weeb-vip/anime-api/internal/db/repositories/catalogue_stats"
	"github.com/weeb-vip/anime-api/tracing"
)

const (
	// MaxDays caps the "added in the last days" window.
	MaxDays = 90
	// DefaultDays is used when the caller asks for fewer than one day.
	DefaultDays = 7
)

type CatalogueStatsServiceImpl interface {
	// Counts returns the catalogue totals and what was added in the last
	// days days (clamped to 1..MaxDays, DefaultDays below 1).
	Counts(ctx context.Context, days int) (*repo.CatalogueCounts, error)
}

type CatalogueStatsService struct {
	Repository repo.CatalogueStatsRepositoryImpl
	Now        func() time.Time
}

func NewCatalogueStatsService(repository repo.CatalogueStatsRepositoryImpl) CatalogueStatsServiceImpl {
	return &CatalogueStatsService{Repository: repository, Now: time.Now}
}

func (s *CatalogueStatsService) Counts(ctx context.Context, days int) (*repo.CatalogueCounts, error) {
	span, spanCtx := tracer.StartSpanFromContext(ctx, "Counts")
	span.SetTag("service", "catalogue_stats")
	span.SetTag("type", "service")
	span.SetTag("environment", tracing.GetEnvironmentTag())
	defer span.Finish()

	if days < 1 {
		days = DefaultDays
	}
	if days > MaxDays {
		days = MaxDays
	}

	return s.Repository.Counts(spanCtx, s.Now().Add(-time.Duration(days)*24*time.Hour))
}
