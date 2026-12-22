package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/uptrace/bun"

	"github.com/MaroonRides/api/internal/db/sync"
)

// upsertSpec inserts columns, or on a conflict sets the update columns of a row where one of them differs.
type upsertSpec struct {
	columns  []string
	conflict []string
	update   []string
}

func upsertChanged[T any](ctx context.Context, db bun.IDB, rows []T, spec upsertSpec) error {
	if len(rows) == 0 {
		return nil
	}

	insert := db.NewInsert().Model(&rows).Column(spec.columns...).Returning("NULL")
	target := bun.In(lo.Map(spec.conflict, func(column string, _ int) bun.Ident { return bun.Ident(column) }))

	if len(spec.update) == 0 {
		_, err := insert.On("CONFLICT (?) DO NOTHING", target).Exec(ctx)
		return err
	}

	insert = insert.
		On("CONFLICT (?) DO UPDATE", target).
		Where(sync.Changed(spec.update, "?TableAlias", "EXCLUDED"))
	for _, column := range spec.update {
		insert = insert.Set("? = EXCLUDED.?", bun.Ident(column), bun.Ident(column))
	}
	_, err := insert.Exec(ctx)
	return err
}

// syncScope narrows a sync to the stored rows it replaces.
type syncScope func(bun.QueryBuilder) bun.QueryBuilder

func whereIn[V any](column string, values []V) syncScope {
	return func(q bun.QueryBuilder) bun.QueryBuilder {
		return q.Where("? IN (?)", bun.Ident(column), bun.In(values))
	}
}

// syncAll upserts rows, then deletes every other row in scope. It returns the stored rows by key.
func syncAll[T any](
	ctx context.Context,
	db *bun.DB,
	rows []T,
	key func(T) string,
	id func(T) uuid.UUID,
	spec upsertSpec,
	scopes ...syncScope,
) (map[string]T, error) {
	var kept map[string]T

	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		rows := lo.UniqBy(rows, key)
		if err := upsertChanged(ctx, tx, rows, spec); err != nil {
			return err
		}

		inScope := func(q bun.QueryBuilder) bun.QueryBuilder {
			for _, scope := range scopes {
				q = scope(q)
			}
			return q
		}

		var stored []T
		if err := tx.NewSelect().Model(&stored).ApplyQueryBuilder(inScope).Scan(ctx); err != nil {
			return err
		}

		wanted := lo.KeyBy(rows, key)
		current, stale := lo.FilterReject(stored, func(row T, _ int) bool { return lo.HasKey(wanted, key(row)) })
		kept = lo.KeyBy(current, key)
		if len(stale) == 0 {
			return nil
		}

		// The scope applies again, so a row that another sync moved out of it since the select stays.
		staleIDs := lo.Map(stale, func(row T, _ int) uuid.UUID { return id(row) })
		_, err := tx.NewDelete().
			Model((*T)(nil)).
			Where("? IN (?)", bun.Ident("id"), bun.In(staleIDs)).
			ApplyQueryBuilder(inScope).
			Exec(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}

	return kept, nil
}
