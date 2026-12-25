package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

type TimetableRepository struct {
	db *model.DB
}

func NewTimetableRepository(db *model.DB) *TimetableRepository {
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
		func(t *model.Timetable) *uuid.UUID { return &t.ID },
		ant.OnConflict(&model.Timetables.StopID).And(ant.F(&model.Timetables.ServiceDate)).
			DoUpdate(ant.F(&model.Timetables.Departures)),
		ant.Eq(&model.Timetables.ServiceDate, serviceDate),
		ant.In(&model.Timetables.StopID, stopIDs...))

	return err
}

// DeleteTimetablesBefore leaves no tombstones, since the app drops past timetables itself every time it starts.
func (r *TimetableRepository) DeleteTimetablesBefore(ctx context.Context, serviceDate time.Time) error {
	return r.db.Tx(ctx, func(tx *model.DB) error {
		if err := sync.SkipTombstones(ctx, tx); err != nil {
			return err
		}
		_, err := tx.Timetables.Where(ant.Lt(&model.Timetables.ServiceDate, serviceDate)).Delete(ctx)
		return err
	})
}
