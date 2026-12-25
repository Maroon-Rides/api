package sync

import (
	"context"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/skudra-go/ant"
)

const (
	reconcileLock = 0x53594e43

	tombstonesSetting = "sync.tombstones"
	tombstonesOff     = "off"
)

// SkipTombstones keeps the deletes in the rest of tx off the stream, for rows every client drops on its own.
func SkipTombstones(ctx context.Context, tx ant.Handle) error {
	_, err := ant.Raw[any](tx, "SELECT set_config(?, ?, true)", tombstonesSetting, tombstonesOff).Exec(ctx)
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
	of := func(row string) string {
		return strings.Join(lo.Map(t.Synced, func(column string, _ int) string {
			return fmt.Sprintf("%s.%q", row, column)
		}), ", ")
	}
	return fmt.Sprintf("(%s) IS DISTINCT FROM (%s)", of("OLD"), of("NEW"))
}

func Reconcile(ctx context.Context, tx ant.Handle, ts []Table) error {
	if _, err := ant.Raw[any](tx, "SELECT pg_advisory_xact_lock(?)", reconcileLock).Exec(ctx); err != nil {
		return fmt.Errorf("take reconcile lock: %w", err)
	}
	if _, err := ant.Raw[any](tx, bumpFunction).Exec(ctx); err != nil {
		return fmt.Errorf("create sync_bump_update_id: %w", err)
	}
	for _, t := range ts {
		if _, err := ant.Raw[any](tx, TriggerDDL(t)).Exec(ctx); err != nil {
			return fmt.Errorf("reconcile triggers on %s: %w", t.Name, err)
		}
	}
	return nil
}
