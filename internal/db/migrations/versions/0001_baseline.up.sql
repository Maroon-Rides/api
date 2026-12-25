-- The schema that the goose migrations left, up to version 20261223043710.

CREATE TABLE "alert" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "sourceId" character varying NOT NULL,
    "title" character varying NOT NULL,
    "description" character varying NOT NULL,
    "timeRangeText" character varying NOT NULL,
    "dailyStartTime" character varying NOT NULL,
    "dailyEndTime" character varying NOT NULL,
    "startsAt" timestamptz NOT NULL,
    "endsAt" timestamptz,
    CONSTRAINT "alert_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "alert_sourceId_key" UNIQUE ("sourceId")
);

CREATE TABLE "alert_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "alertId" uuid NOT NULL,
    CONSTRAINT "alert_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "alert_direction" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "alertId" uuid NOT NULL,
    "directionId" uuid NOT NULL,
    CONSTRAINT "alert_direction_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "alert_direction_uq" UNIQUE ("alertId", "directionId")
);

CREATE TABLE "alert_direction_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "alertDirectionId" uuid NOT NULL,
    CONSTRAINT "alert_direction_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "departure" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "routeId" uuid NOT NULL,
    "stopId" uuid NOT NULL,
    "scheduledAt" timestamptz NOT NULL,
    "estimatedAt" timestamptz,
    "isCancelled" boolean NOT NULL,
    CONSTRAINT "departure_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "departure_slot_uq" UNIQUE ("stopId", "scheduledAt")
);

CREATE TABLE "direction" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "routeId" uuid NOT NULL,
    "sourceId" character varying NOT NULL,
    "destination" character varying NOT NULL,
    "sequence" bigint NOT NULL,
    "path" character varying NOT NULL,
    CONSTRAINT "direction_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "direction_sourceId_key" UNIQUE ("sourceId"),
    CONSTRAINT "direction_route_destination_uq" UNIQUE ("routeId", "destination")
);

CREATE TABLE "direction_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "directionId" uuid NOT NULL,
    CONSTRAINT "direction_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "live_data_subscriptions" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "routeId" uuid NOT NULL,
    "clientId" uuid NOT NULL,
    "lastUpdatedAt" timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "live_data_subscriptions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "route_client_uq" UNIQUE ("routeId", "clientId")
);

CREATE TABLE "route" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "sourceId" character varying NOT NULL,
    "shortName" character varying NOT NULL,
    "longName" character varying NOT NULL,
    "lightColor" character varying NOT NULL,
    "darkColor" character varying NOT NULL,
    "isLoop" boolean NOT NULL,
    "active" boolean NOT NULL DEFAULT true,
    "deactivatedAt" timestamptz,
    "departuresSyncedAt" timestamptz,
    CONSTRAINT "route_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "route_shortName_key" UNIQUE ("shortName"),
    CONSTRAINT "route_sourceId_key" UNIQUE ("sourceId")
);

CREATE TABLE "route_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "routeId" uuid NOT NULL,
    CONSTRAINT "route_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "stop" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "directionId" uuid NOT NULL,
    "sourceId" character varying NOT NULL,
    "name" character varying NOT NULL,
    "lat" double precision NOT NULL,
    "lon" double precision NOT NULL,
    "amenities" jsonb NOT NULL,
    "sequence" bigint NOT NULL,
    "isTimepoint" boolean NOT NULL DEFAULT false,
    CONSTRAINT "stop_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "stop_direction_source_uq" UNIQUE ("directionId", "sourceId")
);

CREATE TABLE "stop_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "stopId" uuid NOT NULL,
    CONSTRAINT "stop_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "sync_metadata" (
    "key" character varying NOT NULL,
    "value" uuid NOT NULL,
    CONSTRAINT "sync_metadata_pkey" PRIMARY KEY ("key")
);

CREATE TABLE "timetable" (
    "updatedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "updateId" uuid NOT NULL DEFAULT uuidv7(),
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "stopId" uuid NOT NULL,
    "serviceDate" date NOT NULL,
    "departures" timestamptz[] NOT NULL,
    CONSTRAINT "timetable_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "timetable_slot_uq" UNIQUE ("stopId", "serviceDate")
);

CREATE TABLE "timetable_audit" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "deletedAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    "timetableId" uuid NOT NULL,
    CONSTRAINT "timetable_audit_pkey" PRIMARY KEY ("id")
);

CREATE TABLE "vehicle" (
    "id" uuid NOT NULL DEFAULT uuidv7(),
    "sourceId" character varying NOT NULL,
    "routeId" uuid NOT NULL,
    "directionId" uuid NOT NULL,
    "name" character varying NOT NULL,
    "lat" double precision NOT NULL,
    "lon" double precision NOT NULL,
    "heading" double precision NOT NULL,
    "speed" double precision NOT NULL,
    "passengers" bigint NOT NULL,
    "capacity" bigint NOT NULL,
    "amenities" jsonb NOT NULL,
    "seenAt" timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT "vehicle_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "vehicle_sourceId_key" UNIQUE ("sourceId")
);

CREATE INDEX "alert_updateId_idx" ON "alert" ("updateId");

CREATE INDEX "alert_audit_deletedAt_idx" ON "alert_audit" ("deletedAt");

CREATE INDEX "alert_direction_updateId_idx" ON "alert_direction" ("updateId");

CREATE INDEX "alert_direction_audit_deletedAt_idx" ON "alert_direction_audit" ("deletedAt");

CREATE INDEX "direction_updateId_idx" ON "direction" ("updateId");

CREATE INDEX "direction_audit_deletedAt_idx" ON "direction_audit" ("deletedAt");

CREATE INDEX "route_updateId_idx" ON "route" ("updateId");

CREATE INDEX "route_audit_deletedAt_idx" ON "route_audit" ("deletedAt");

CREATE INDEX "stop_updateId_idx" ON "stop" ("updateId");

CREATE INDEX "stop_audit_deletedAt_idx" ON "stop_audit" ("deletedAt");

CREATE INDEX "timetable_updateId_idx" ON "timetable" ("updateId");

CREATE INDEX "timetable_audit_deletedAt_idx" ON "timetable_audit" ("deletedAt");

ALTER TABLE "alert_direction" ADD CONSTRAINT "alert_direction_alertId_fkey" FOREIGN KEY ("alertId") REFERENCES "alert" ("id") ON DELETE CASCADE;

ALTER TABLE "alert_direction" ADD CONSTRAINT "alert_direction_directionId_fkey" FOREIGN KEY ("directionId") REFERENCES "direction" ("id") ON DELETE CASCADE;

ALTER TABLE "departure" ADD CONSTRAINT "departure_routeId_fkey" FOREIGN KEY ("routeId") REFERENCES "route" ("id") ON DELETE CASCADE;

ALTER TABLE "departure" ADD CONSTRAINT "departure_stopId_fkey" FOREIGN KEY ("stopId") REFERENCES "stop" ("id") ON DELETE CASCADE;

ALTER TABLE "direction" ADD CONSTRAINT "direction_routeId_fkey" FOREIGN KEY ("routeId") REFERENCES "route" ("id") ON DELETE CASCADE;

ALTER TABLE "live_data_subscriptions" ADD CONSTRAINT "live_data_subscriptions_routeId_fkey" FOREIGN KEY ("routeId") REFERENCES "route" ("id") ON DELETE CASCADE;

ALTER TABLE "stop" ADD CONSTRAINT "stop_directionId_fkey" FOREIGN KEY ("directionId") REFERENCES "direction" ("id") ON DELETE CASCADE;

ALTER TABLE "timetable" ADD CONSTRAINT "timetable_stopId_fkey" FOREIGN KEY ("stopId") REFERENCES "stop" ("id") ON DELETE CASCADE;

ALTER TABLE "vehicle" ADD CONSTRAINT "vehicle_directionId_fkey" FOREIGN KEY ("directionId") REFERENCES "direction" ("id") ON DELETE CASCADE;

ALTER TABLE "vehicle" ADD CONSTRAINT "vehicle_routeId_fkey" FOREIGN KEY ("routeId") REFERENCES "route" ("id") ON DELETE CASCADE;
