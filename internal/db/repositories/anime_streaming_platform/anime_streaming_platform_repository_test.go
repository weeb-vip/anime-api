package anime_streaming_platform

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/weeb-vip/anime-api/internal/db"
)

// dryRun builds SQL without a database and records each statement.
func dryRun(t *testing.T) (*AnimeStreamingPlatformRepository, *[]string) {
	t.Helper()
	g, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	var statements []string
	require.NoError(t, g.Callback().Query().After("gorm:query").Register("test:capture", func(tx *gorm.DB) {
		statements = append(statements, tx.Statement.SQL.String())
	}))

	return &AnimeStreamingPlatformRepository{db: &db.DB{DB: g}}, &statements
}

func TestFindByAnimeIDs_OneQueryForAllIDs(t *testing.T) {
	repo, statements := dryRun(t)

	got, err := repo.FindByAnimeIDs(context.Background(), []string{"a", "b", "c"})

	require.NoError(t, err)
	assert.Empty(t, got)
	require.Len(t, *statements, 1)
	assert.Contains(t, (*statements)[0], `FROM "anime_streaming_platform" WHERE anime_id IN ($1,$2,$3)`)
}

func TestFindByAnimeIDs_NoIDsNoQuery(t *testing.T) {
	repo, statements := dryRun(t)

	got, err := repo.FindByAnimeIDs(context.Background(), nil)

	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, *statements)
}
