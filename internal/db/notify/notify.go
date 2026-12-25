// Package notify publishes row changes over postgres LISTEN/NOTIFY.
package notify

import (
	"context"
	"fmt"

	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
)

const reconcileLock = 0x4e4f5449

// LiveDataSubscriptionsChannel carries the routeId of a route's first subscription.
const LiveDataSubscriptionsChannel = "live_data_subscriptions"

// LiveDataAvailableChannel carries the routeId of a route whose departures became fresh.
const LiveDataAvailableChannel = "live_data_available"

// VehiclesChannel and DeparturesChannel carry the routeId of a route whose rows changed.
const (
	VehiclesChannel   = "vehicles_changed"
	DeparturesChannel = "departures_changed"
)

// Upserts that hit the conflict path are UPDATEs, so a refreshed subscription stays quiet.
// Two clients subscribing to the same route at once can't see each other's uncommitted
// rows, so both may notify: a duplicate is possible, a missed route is not.
var liveDataSubscriptionsDDL = fmt.Sprintf(`
CREATE OR REPLACE FUNCTION live_data_subscriptions_notify() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM "live_data_subscriptions"
    WHERE "routeId" = NEW."routeId" AND "id" <> NEW."id"
  ) THEN
    PERFORM pg_notify('%[1]s', NEW."routeId"::text);
  END IF;
  RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS live_data_subscriptions_notify ON "live_data_subscriptions";
CREATE TRIGGER live_data_subscriptions_notify
  AFTER INSERT ON "live_data_subscriptions"
  FOR EACH ROW EXECUTE FUNCTION live_data_subscriptions_notify();`, LiveDataSubscriptionsChannel)

var liveDataAvailableDDL = fmt.Sprintf(`
CREATE OR REPLACE FUNCTION live_data_available_notify() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  PERFORM pg_notify('%[1]s', NEW."id"::text);
  RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS live_data_available_notify ON "route";
CREATE TRIGGER live_data_available_notify
  AFTER UPDATE OF "departuresSyncedAt" ON "route"
  FOR EACH ROW WHEN (
    OLD."departuresSyncedAt" IS NULL
    OR NEW."departuresSyncedAt" - OLD."departuresSyncedAt" >= make_interval(secs => %[2]v)
  )
  EXECUTE FUNCTION live_data_available_notify();`, LiveDataAvailableChannel, model.DeparturesFreshFor.Seconds())

// Postgres folds identical notifications within a transaction, so a sync that
// touches every row of a route still notifies that route once. A sync also writes
// rows that did not change, and those stay quiet.
const routeRowsChangedFunctionDDL = `
CREATE OR REPLACE FUNCTION route_rows_changed_notify() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN
    RETURN NULL;
  END IF;
  IF TG_OP IN ('UPDATE', 'DELETE') THEN
    PERFORM pg_notify(TG_ARGV[0], OLD."routeId"::text);
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') THEN
    PERFORM pg_notify(TG_ARGV[0], NEW."routeId"::text);
  END IF;
  RETURN NULL;
END;
$$;`

func routeRowsChangedTriggerDDL(table, channel string) string {
	return fmt.Sprintf(`
DROP TRIGGER IF EXISTS route_rows_changed_notify ON %[1]q;
CREATE TRIGGER route_rows_changed_notify
  AFTER INSERT OR UPDATE OR DELETE ON %[1]q
  FOR EACH ROW EXECUTE FUNCTION route_rows_changed_notify('%[2]s');`, table, channel)
}

func Reconcile(ctx context.Context, db *model.DB) error {
	return db.Tx(ctx, func(tx *model.DB) error {
		if _, err := ant.Raw[any](tx, "SELECT pg_advisory_xact_lock(?)", reconcileLock).Exec(ctx); err != nil {
			return fmt.Errorf("take reconcile lock: %w", err)
		}
		if _, err := ant.Raw[any](tx, liveDataSubscriptionsDDL).Exec(ctx); err != nil {
			return fmt.Errorf("reconcile live_data_subscriptions notify trigger: %w", err)
		}
		if _, err := ant.Raw[any](tx, liveDataAvailableDDL).Exec(ctx); err != nil {
			return fmt.Errorf("reconcile live_data_available notify trigger: %w", err)
		}
		if _, err := ant.Raw[any](tx, routeRowsChangedFunctionDDL).Exec(ctx); err != nil {
			return fmt.Errorf("reconcile route rows changed function: %w", err)
		}
		for table, channel := range routeRowsChangedTables {
			if _, err := ant.Raw[any](tx, routeRowsChangedTriggerDDL(table, channel)).Exec(ctx); err != nil {
				return fmt.Errorf("reconcile %s notify trigger: %w", table, err)
			}
		}
		return nil
	})
}

var routeRowsChangedTables = map[string]string{
	"vehicle":   VehiclesChannel,
	"departure": DeparturesChannel,
}
