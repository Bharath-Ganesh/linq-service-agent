package db

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect creates a pgxpool connection from the given DATABASE_URL.
// It panics if the connection cannot be established — the server cannot run without Postgres.
func Connect(databaseURL string) *pgxpool.Pool {
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		panic(fmt.Sprintf("db: connect: %v", err))
	}
	if err := pool.Ping(context.Background()); err != nil {
		panic(fmt.Sprintf("db: ping: %v", err))
	}
	log.Printf("db: connected to Postgres")
	return pool
}

// RunMigrations executes all *.sql files in the migrations directory in lexicographic order.
// It is idempotent — all SQL statements use IF NOT EXISTS guards.
func RunMigrations(pool *pgxpool.Pool, migrationsDir string) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Printf("db: migrations dir not found (%s): %v — skipping", migrationsDir, err)
		return
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, filepath.Join(migrationsDir, e.Name()))
		}
	}
	sort.Strings(files)

	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			log.Fatalf("db: read migration %s: %v", f, err)
		}
		if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
			log.Fatalf("db: execute migration %s: %v", f, err)
		}
		log.Printf("db: applied migration %s", filepath.Base(f))
	}
}
