package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type tracedRow struct {
	ID   string
	Name string
}

// dryRunDB runs every callback, ours included, without a database: DryRun
// builds the SQL and skips executing it, and the pool is never dialled.
func dryRunDB(t *testing.T) (*gorm.DB, *tracetest.SpanRecorder) {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)
	require.NoError(t, db.Use(&TracingPlugin{}))
	return db, recorder
}

func spanNames(r *tracetest.SpanRecorder) []string {
	var names []string
	for _, s := range r.Ended() {
		names = append(names, s.Name())
	}
	return names
}

func TestTracingPlugin_SpansEveryKindOfRead(t *testing.T) {
	cases := map[string]func(db *gorm.DB){
		"Find":       func(db *gorm.DB) { var rows []tracedRow; db.Table("t").Find(&rows) },
		"Count":      func(db *gorm.DB) { var n int64; db.Table("t").Count(&n) },
		"Raw + Scan": func(db *gorm.DB) { var ok bool; db.Raw("SELECT EXISTS (SELECT 1 FROM t WHERE id = ?)", "1").Scan(&ok) },
		"Scan":       func(db *gorm.DB) { var rows []tracedRow; db.Table("t").Select("id, name").Scan(&rows) },
		"Pluck":      func(db *gorm.DB) { var names []string; db.Table("t").Pluck("name", &names) },
		"Exec":       func(db *gorm.DB) { db.Exec("UPDATE t SET name = ? WHERE id = ?", "a", "1") },
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			db, recorder := dryRunDB(t)
			run(db.WithContext(context.Background()))
			assert.Len(t, recorder.Ended(), 1, "spans: %v", spanNames(recorder))
		})
	}
}

func TestTracingPlugin_RawScanIsAChildOfTheRequest(t *testing.T) {
	db, recorder := dryRunDB(t)
	ctx, parent := otel.Tracer("test").Start(context.Background(), "resolver")

	var ok bool
	db.WithContext(ctx).Raw("SELECT EXISTS (SELECT 1 FROM t WHERE id = ?)", "1").Scan(&ok)
	parent.End()

	var gormSpan sdktrace.ReadOnlySpan
	for _, s := range recorder.Ended() {
		if s.Name() == "GORM SELECT" {
			gormSpan = s
		}
	}
	require.NotNil(t, gormSpan, "spans: %v", spanNames(recorder))
	assert.Equal(t, parent.SpanContext().SpanID(), gormSpan.Parent().SpanID())
	assert.Equal(t, parent.SpanContext().TraceID(), gormSpan.SpanContext().TraceID())
}

func TestSQLPrefix_ShortStatementDoesNotPanic(t *testing.T) {
	assert.Equal(t, "SELECT 1", sqlPrefix("SELECT 1", 20))
	assert.Equal(t, "SELECT * FROM anime ", sqlPrefix("SELECT * FROM anime WHERE id = $1", 20))
}
