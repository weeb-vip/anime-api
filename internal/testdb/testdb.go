// Package testdb opens the database for integration tests that need real SQL.
//
// They run only when TEST_DB_PORT is set, against a database with the
// migrations applied:
//
//	docker run -d --name anime-api-test-pg -e POSTGRES_USER=weeb \
//	  -e POSTGRES_PASSWORD=mysecretpassword -e POSTGRES_DB=weeb -p 55432:5432 postgres:16-alpine
//	DBPORT=55432 DBSSL=disable go run cmd/main.go migrate up
//	TEST_DB_PORT=55432 go test ./...
package testdb

import (
	"os"
	"strconv"
	"testing"

	"github.com/weeb-vip/anime-api/config"
	"github.com/weeb-vip/anime-api/internal/db"
)

// Open returns the test database, or skips the test when none is configured.
func Open(t *testing.T) *db.DB {
	t.Helper()
	raw := os.Getenv("TEST_DB_PORT")
	if raw == "" {
		t.Skip("TEST_DB_PORT not set; skipping database integration test")
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("TEST_DB_PORT: %v", err)
	}
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}
	return db.NewDatabase(config.DBConfig{
		Host:     host,
		Port:     uint(port),
		User:     "weeb",
		Password: "mysecretpassword",
		DataBase: "weeb",
		SSLMode:  "disable",
	})
}
