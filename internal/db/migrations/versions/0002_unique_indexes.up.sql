-- ant makes a unique index for several columns, where the baseline has a unique constraint.
-- No row changes: each table gets the same rule under the same name, in one transaction.

ALTER TABLE "alert_direction" DROP CONSTRAINT "alert_direction_uq";
CREATE UNIQUE INDEX "alert_direction_uq" ON "alert_direction" ("alertId", "directionId");

ALTER TABLE "departure" DROP CONSTRAINT "departure_slot_uq";
CREATE UNIQUE INDEX "departure_slot_uq" ON "departure" ("stopId", "scheduledAt");

ALTER TABLE "direction" DROP CONSTRAINT "direction_route_destination_uq";
CREATE UNIQUE INDEX "direction_route_destination_uq" ON "direction" ("routeId", "destination");

ALTER TABLE "live_data_subscriptions" DROP CONSTRAINT "route_client_uq";
CREATE UNIQUE INDEX "route_client_uq" ON "live_data_subscriptions" ("routeId", "clientId");

ALTER TABLE "stop" DROP CONSTRAINT "stop_direction_source_uq";
CREATE UNIQUE INDEX "stop_direction_source_uq" ON "stop" ("directionId", "sourceId");

ALTER TABLE "timetable" DROP CONSTRAINT "timetable_slot_uq";
CREATE UNIQUE INDEX "timetable_slot_uq" ON "timetable" ("stopId", "serviceDate");
