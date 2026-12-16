package work

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/weeb-vip/anime-api/internal/db"
)

// capturedSQL builds a repository over a DryRun connection -- the SQL is
// generated but never sent, and the pool is never dialled -- and returns the
// statement of the last query it ran.
func capturedSQL(t *testing.T) (*WorkRepository, *string) {
	t.Helper()
	gdb, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	var sql string
	require.NoError(t, gdb.Callback().Query().After("gorm:query").Register("test:capture", func(tx *gorm.DB) {
		sql = tx.Statement.SQL.String()
	}))
	return &WorkRepository{db: &db.DB{DB: gdb}}, &sql
}

// Works with no member count must not lead the Still Publishing shelf. Without
// NULLS LAST postgres sorts them first on DESC, and production filled the
// homepage row with them.
func TestCurrentlyPublishing_PutsWorksWithoutMembersLast(t *testing.T) {
	repo, sql := capturedSQL(t)

	_, err := repo.CurrentlyPublishing(context.Background(), 12)
	require.NoError(t, err)

	require.Contains(t, *sql, "ORDER BY members desc nulls last, id")
}
