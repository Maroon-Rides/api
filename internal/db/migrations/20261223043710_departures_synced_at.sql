-- +goose Up
-- these triggers use liveDataAvailable; reconcile recreates the available one after migrating
DROP TRIGGER IF EXISTS live_data_available_notify ON "route";
DROP TRIGGER IF EXISTS live_data_subscriptions_unavailable ON "live_data_subscriptions";
DROP FUNCTION IF EXISTS live_data_subscriptions_unavailable();
-- modify "route" table
ALTER TABLE "route" DROP COLUMN "liveDataAvailable", ADD COLUMN "departuresSyncedAt" timestamptz NULL;

-- +goose Down
-- the available trigger uses departuresSyncedAt; reconcile recreates it after migrating
DROP TRIGGER IF EXISTS live_data_available_notify ON "route";
-- reverse: modify "route" table
ALTER TABLE "route" DROP COLUMN "departuresSyncedAt", ADD COLUMN "liveDataAvailable" boolean NOT NULL DEFAULT false;
