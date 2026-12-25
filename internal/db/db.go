// Package db opens the application database and brings its schema up to date.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bwees/gusset"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/MaroonRides/api/internal/db/migrations"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/notify"
	"github.com/MaroonRides/api/internal/db/sync"
)

const connMaxIdleTime = 5 * time.Minute

type Config struct {
	URL gusset.Secret `env:"URL,required"`
	// Every replica of every app opens up to this many, and together they must stay under the server's max_connections.
	MaxConns int `env:"MAX_CONNS" envDefault:"20" minimum:"1"`
}

func New(c Config) (*bun.DB, error) {
	bundb, err := Open(c.URL.Reveal())
	if err != nil {
		return nil, err
	}
	bundb.SetMaxOpenConns(c.MaxConns)
	bundb.SetMaxIdleConns(c.MaxConns)
	bundb.SetConnMaxIdleTime(connMaxIdleTime)
	return bundb, nil
}

// Migrator is opt-in so only one app owns schema changes.
type Migrator struct {
	db *bun.DB
}

func NewMigrator(db *bun.DB) *Migrator {
	return &Migrator{db: db}
}

func (m *Migrator) Migrate(ctx context.Context) error {
	return Migrate(ctx, m.db)
}

func Open(dsn string) (*bun.DB, error) {
	sqldb, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return bun.NewDB(sqldb, pgdialect.New()), nil
}

// Migrate applies the goose migrations, then reconciles the trigger layer. The
// triggers live outside the migrations because atlas OSS does not inspect them
// -- a declarative round-trip would silently drop them.
func Migrate(ctx context.Context, db *bun.DB) error {
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.UpContext(ctx, db.DB, "."); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if err := sync.Reconcile(ctx, db, model.SyncTables); err != nil {
		return fmt.Errorf("reconcile sync triggers: %w", err)
	}
	if err := notify.Reconcile(ctx, db); err != nil {
		return fmt.Errorf("reconcile notify triggers: %w", err)
	}
	return nil
}
