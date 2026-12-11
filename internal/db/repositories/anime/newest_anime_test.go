package anime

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
func dryRun(t *testing.T) (*AnimeRepository, *[]string) {
	t.Helper()
	g, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	var statements []string
	require.NoError(t, g.Callback().Query().After("gorm:query").Register("test:capture", func(tx *gorm.DB) {
		statements = append(statements, tx.Statement.SQL.String())
	}))

	return &AnimeRepository{db: &db.DB{DB: g}}, &statements
}

func TestNewestAnimeColumns_SelectsOnlyTheGivenColumns(t *testing.T) {
	repo, statements := dryRun(t)

	_, err := repo.NewestAnimeColumns(context.Background(), 100000,
		[]string{"id", "url_slug", "synopsis", "status", "updated_at"})

	require.NoError(t, err)
	require.Len(t, *statements, 1)
	assert.Equal(t,
		`SELECT "id","url_slug","synopsis","status","updated_at" FROM "anime" ORDER BY created_at desc, id LIMIT $1`,
		(*statements)[0])
}

// The unprojected path is unchanged: callers that need whole rows still get them.
func TestNewestAnime_StillReadsWholeRows(t *testing.T) {
	repo, statements := dryRun(t)

	_, err := repo.NewestAnime(context.Background(), 20)

	require.NoError(t, err)
	require.Len(t, *statements, 1)
	assert.Equal(t, `SELECT * FROM "anime" ORDER BY created_at desc, id LIMIT $1`, (*statements)[0])
}
