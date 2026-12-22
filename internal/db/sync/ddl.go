package sync

import (
	"context"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/uptrace/bun"
)

const (
	reconcileLock = 0x53594e43

	tombstonesSetting = "sync.tombstones"
	tombstonesOff     = "off"
)

// SkipTombstones keeps the deletes in the rest of tx off the stream, for rows every client drops on its own.
func SkipTombstones(ctx context.Context, tx bun.Tx) error {
	_, err := tx.ExecContext(ctx, "SELECT set_config(?, ?, true)", tombstonesSetting, tombstonesOff)
	return err
}

const bumpFunction = `
CREATE OR REPLACE FUNCTION sync_bump_update_id() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW."updatedAt" := clock_timestamp();
  NEW."updateId" := uuidv7();
  RETURN NEW;
END;
$$;`

const tombstoneTemplate = `
CREATE OR REPLACE FUNCTION %[1]s_sync_tombstone() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO "%[3]s" (%[4]s) SELECT %[2]s FROM deleted
  WHERE current_setting('%[6]s', true) IS DISTINCT FROM '%[7]s';
  RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS %[1]s_sync_bump ON "%[1]s";
CREATE TRIGGER %[1]s_sync_bump
  BEFORE UPDATE ON "%[1]s"
  FOR EACH ROW WHEN (%[5]s)
  EXECUTE FUNCTION sync_bump_update_id();

DROP TRIGGER IF EXISTS %[1]s_sync_tombstone ON "%[1]s";
CREATE TRIGGER %[1]s_sync_tombstone
  AFTER DELETE ON "%[1]s"
  REFERENCING OLD TABLE AS deleted
  FOR EACH STATEMENT EXECUTE FUNCTION %[1]s_sync_tombstone();`

func TriggerDDL(t Table) string {
	return fmt.Sprintf(tombstoneTemplate, t.Name, fmt.Sprintf("%q", t.Key), t.Audit, fmt.Sprintf("%q", t.AuditKey), changedRow(t), tombstonesSetting, tombstonesOff)
}

// changedRow compares every column the model did not tag nosync, so rewriting a
// server-only column does not mint an updateId and push an identical row to
// every client.
func changedRow(t Table) string {
	return Changed(t.Synced, "OLD", "NEW")
}

// Changed is a SQL condition that holds when any of the columns differs between two rows, such as OLD and NEW.
func Changed(columns []string, before, after string) string {
	of := func(row string) string {
		return strings.Join(lo.Map(columns, func(column string, _ int) string {
			return fmt.Sprintf("%s.%q", row, column)
		}), ", ")
	}
	return fmt.Sprintf("(%s) IS DISTINCT FROM (%s)", of(before), of(after))
}

func IndexDDL(ts []Table) string {
	var b strings.Builder
	for _, t := range ts {
		fmt.Fprintf(&b, "CREATE INDEX %[1]q ON %[2]q (%[3]q);\n", t.Name+"_updateId_idx", t.Name, UpsertColumn)
		fmt.Fprintf(&b, "CREATE INDEX %[1]q ON %[2]q (\"deletedAt\");\n", t.Audit+"_deletedAt_idx", t.Audit)
	}
	return b.String()
}

func Reconcile(ctx context.Context, db *bun.DB, ts []Table) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(?)", reconcileLock); err != nil {
			return fmt.Errorf("take reconcile lock: %w", err)
		}
		if _, err := tx.ExecContext(ctx, bumpFunction); err != nil {
			return fmt.Errorf("create sync_bump_update_id: %w", err)
		}
		for _, t := range ts {
			if _, err := tx.ExecContext(ctx, TriggerDDL(t)); err != nil {
				return fmt.Errorf("reconcile triggers on %s: %w", t.Name, err)
			}
		}
		return nil
	})
}
