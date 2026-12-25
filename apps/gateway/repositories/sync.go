package repositories

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

// Rows minted within this window may still sit in an uncommitted write, so a
// stream leaves them for the next sync.
const NowIDLag = time.Millisecond

type SyncRepository struct {
	db *model.DB
}

func NewSyncRepository(db *model.DB) *SyncRepository {
	return &SyncRepository{db: db}
}

func (r *SyncRepository) NowID(ctx context.Context) (uuid.UUID, error) {
	id, err := ant.Raw[uuid.UUID](r.db, "SELECT uuidv7(-make_interval(secs => ?))", NowIDLag.Seconds()).First(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("mint now id: %w", err)
	}
	return *id, nil
}

const oldestOpenWrite = `
SELECT least(now(), min(activity.xact_start))
FROM pg_locks AS lock
JOIN pg_class AS class ON class.oid = lock.relation
JOIN pg_stat_activity AS activity ON activity.pid = lock.pid
WHERE lock.mode = 'RowExclusiveLock'
  AND activity.datname = current_database()
  AND class.relname IN (?)`

// SettledID returns an id older than every write to a synced table that has not committed yet.
// Such a write can still commit rows with ids from any time since its transaction started.
func (r *SyncRepository) SettledID(ctx context.Context) (uuid.UUID, error) {
	tables := lo.FlatMap(model.SyncTables, func(t sync.Table, _ int) []string { return []string{t.Name, t.Audit} })

	settled, err := ant.Raw[time.Time](r.db, oldestOpenWrite, tables).First(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("read oldest open write: %w", err)
	}
	return sync.OldestID(settled.Add(-NowIDLag)), nil
}

// ResetBefore returns the reset floor, or a nil uuid when none is set.
func (r *SyncRepository) ResetBefore(ctx context.Context) (uuid.UUID, error) {
	meta, err := r.db.SyncMetadata.Find(ctx, model.SyncMetadataKeys.ResetBefore)
	if errors.Is(err, ant.ErrNotFound) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("read reset floor: %w", err)
	}
	return meta.Value, nil
}

// RowsBetween yields the rows or tombstones of M positioned after `after` and before `before`, oldest first.
// A nil `after` starts from the beginning.
func RowsBetween[M sync.Row](ctx context.Context, r *SyncRepository, after, before uuid.UUID) iter.Seq2[M, error] {
	position := sync.Column[M]()
	return sync.TableOf[M](r.db).
		Where(ant.Gt(position, after), ant.Lt(position, before)).
		OrderBy(position).
		Each(ctx)
}

// NewestDelete yields the newest tombstone of A written before `before`, if there is one.
func NewestDelete[A sync.Row](ctx context.Context, r *SyncRepository, before uuid.UUID) iter.Seq2[A, error] {
	position := sync.Column[A]()
	return sync.TableOf[A](r.db).Where(ant.Lt(position, before)).OrderByDesc(position).Limit(1).Each(ctx)
}
