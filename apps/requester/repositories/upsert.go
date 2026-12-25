package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

// syncAll upserts rows, then deletes every other row in scope. It returns the stored rows by key.
func syncAll[T any](
	ctx context.Context,
	db *model.DB,
	rows []T,
	key func(T) string,
	id func(*T) *uuid.UUID,
	conflict *ant.Conflict,
	scope ...ant.Cond,
) (map[string]T, error) {
	var kept map[string]T

	err := db.Tx(ctx, func(tx *model.DB) error {
		table := sync.TableOf[T](tx)
		rows := lo.UniqBy(rows, key)
		if _, err := table.InsertMany(ctx, ant.Pointers(rows), ant.WithConflict(conflict)); err != nil {
			return err
		}

		stored, err := table.Where(scope...).All(ctx)
		if err != nil {
			return err
		}

		wanted := lo.KeyBy(rows, key)
		current, stale := lo.FilterReject(stored, func(row *T, _ int) bool { return lo.HasKey(wanted, key(*row)) })
		kept = lo.KeyBy(lo.FromSlicePtr(current), key)
		if len(stale) == 0 {
			return nil
		}

		// The scope applies again, so a row that another sync moved out of it since the select stays.
		staleIDs := lo.Map(stale, func(row *T, _ int) uuid.UUID { return *id(row) })
		_, err = table.Where(scope...).Where(ant.In(id(ant.Fields[T]()), staleIDs...)).Delete(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}

	return kept, nil
}
