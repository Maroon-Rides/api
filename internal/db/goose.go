package db

import (
	"context"

	"github.com/skudra-go/ant/migrate"

	"github.com/MaroonRides/api/internal/db/model"
)

// The schema that release 1.9.4 left.
const gooseBaseline = "0001"

// adoptGooseDatabase records the baseline as applied without running it, so a database from release 1.9.4 keeps its rows.
// Delete this file in the release after the one that adds it.
func adoptGooseDatabase(ctx context.Context, db *model.DB, config migrate.Config) error {
	if err := migrate.Baseline(ctx, db, gooseBaseline, config); err != nil {
		return err
	}
	return migrate.Up(ctx, db, config)
}
