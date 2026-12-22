package repositories

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/uptrace/bun"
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
	target := columnList("", spec.conflict)

	if len(spec.update) == 0 {
		_, err := insert.On("CONFLICT (" + target + ") DO NOTHING").Exec(ctx)
		return err
	}

	insert = insert.
		On("CONFLICT (" + target + ") DO UPDATE").
		Where("(" + columnList("?TableAlias.", spec.update) + ") IS DISTINCT FROM (" + columnList("EXCLUDED.", spec.update) + ")")
	for _, column := range spec.update {
		insert = insert.Set("? = EXCLUDED.?", bun.Ident(column), bun.Ident(column))
	}
	_, err := insert.Exec(ctx)
	return err
}

func columnList(prefix string, columns []string) string {
	return strings.Join(lo.Map(columns, func(column string, _ int) string {
		return fmt.Sprintf("%s%q", prefix, column)
	}), ", ")
}

// syncScope narrows a sync to the stored rows it replaces.
type syncScope func(*bun.SelectQuery) *bun.SelectQuery

func whereIn[V any](column string, values []V) syncScope {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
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

		var stored []T
		query := tx.NewSelect().Model(&stored)
		for _, scope := range scopes {
			query = scope(query)
		}
		if err := query.Scan(ctx); err != nil {
			return err
		}

		wanted := lo.KeyBy(rows, key)
		current, stale := lo.FilterReject(stored, func(row T, _ int) bool { return lo.HasKey(wanted, key(row)) })
		kept = lo.KeyBy(current, key)
		if len(stale) == 0 {
			return nil
		}

		staleIDs := lo.Map(stale, func(row T, _ int) uuid.UUID { return id(row) })
		_, err := tx.NewDelete().Model((*T)(nil)).Where("? IN (?)", bun.Ident("id"), bun.In(staleIDs)).Exec(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}

	return kept, nil
}
