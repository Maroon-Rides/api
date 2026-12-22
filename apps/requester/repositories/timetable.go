package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

type TimetableRepository struct {
	db *bun.DB
}

func NewTimetableRepository(db *bun.DB) *TimetableRepository {
	return &TimetableRepository{db: db}
}

// SyncTimetables replaces one service date's timetables for the given stops,
// leaving stops that were not fetched untouched.
func (r *TimetableRepository) SyncTimetables(ctx context.Context, serviceDate time.Time, stopIDs []uuid.UUID, timetables []model.Timetable) error {
	if len(stopIDs) == 0 {
		return nil
	}

	_, err := syncAll(ctx, r.db, timetables,
		func(t model.Timetable) string { return t.StopID.String() + t.ServiceDate.Format(time.DateOnly) },
		func(t model.Timetable) uuid.UUID { return t.ID },
		upsertSpec{
			columns:  []string{"stopId", "serviceDate", "departures"},
			conflict: `CONFLICT ("stopId", "serviceDate") DO UPDATE`,
			set:      `"departures" = EXCLUDED."departures"`,
		},
		whereIn("serviceDate", []string{serviceDate.Format(time.DateOnly)}),
		whereIn("stopId", stopIDs))

	return err
}

// DeleteTimetablesBefore leaves no tombstones, since the app drops past timetables itself every time it starts.
func (r *TimetableRepository) DeleteTimetablesBefore(ctx context.Context, serviceDate time.Time) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := sync.SkipTombstones(ctx, tx); err != nil {
			return err
		}
		_, err := tx.NewDelete().
			Model(&model.Timetable{}).
			Where("? < ?", bun.Ident("serviceDate"), serviceDate.Format(time.DateOnly)).
			Exec(ctx)
		return err
	})
}
