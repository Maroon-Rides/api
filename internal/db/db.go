// Package db opens the application database and brings its schema up to date.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bwees/gusset"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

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

func New(c Config) (*model.DB, error) {
	database, err := Open(c.URL.Reveal())
	if err != nil {
		return nil, err
	}
	pool := database.DB()
	pool.SetMaxOpenConns(c.MaxConns)
	pool.SetMaxIdleConns(c.MaxConns)
	pool.SetConnMaxIdleTime(connMaxIdleTime)
	return database, nil
}

// Migrator is opt-in so only one app owns schema changes.
type Migrator struct {
	db  *model.DB
	dsn string
}

func NewMigrator(c Config, db *model.DB) *Migrator {
	return &Migrator{db: db, dsn: c.URL.Reveal()}
}

func (m *Migrator) Migrate(ctx context.Context) error {
	return Migrate(ctx, m.db, m.dsn)
}

func Open(dsn string) (*model.DB, error) {
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return ant.Wrap[model.DB](postgres.Dialect, pool, sync.Varchar)
}

// Migrate applies the migrations, then reconciles the triggers, which the models describe but ant does not write.
func Migrate(ctx context.Context, db *model.DB, dsn string) error {
	config := migrate.Config{FS: migrations.FS}
	err := migrate.Up(ctx, db, config)
	if errors.Is(err, migrate.ErrNotBaselined) {
		err = adoptGooseDatabase(ctx, db, dsn, config)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	err = db.Tx(ctx, func(tx *model.DB) error { return sync.Reconcile(ctx, tx, model.SyncTables) })
	if err != nil {
		return fmt.Errorf("reconcile sync triggers: %w", err)
	}
	if err := notify.Reconcile(ctx, db); err != nil {
		return fmt.Errorf("reconcile notify triggers: %w", err)
	}
	return nil
}
