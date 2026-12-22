package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
	"github.com/samber/lo"
	"github.com/uptrace/bun"
)

type RouteDataRepository struct {
	db *bun.DB
}

func NewRouteDataRepository(db *bun.DB) *RouteDataRepository {
	return &RouteDataRepository{db: db}
}

func (r *RouteDataRepository) GetActiveRoutes(ctx context.Context) ([]model.Route, error) {
	var routes []model.Route
	err := r.db.NewSelect().Model(&[]model.Route{}).Where("active = TRUE").Scan(ctx, &routes)

	return routes, err
}

func (r *RouteDataRepository) GetRoute(ctx context.Context, routeID uuid.UUID) (model.Route, error) {
	var route model.Route
	err := r.db.NewSelect().Model(&route).Where("? = ?", bun.Ident("id"), routeID).Scan(ctx)

	return route, err
}

func (r *RouteDataRepository) GetDirections(ctx context.Context) ([]model.Direction, error) {
	var directions []model.Direction
	err := r.db.NewSelect().Model(&[]model.Direction{}).Scan(ctx, &directions)

	return directions, err
}

type DirectionSourceIDs struct {
	DirectionSourceID string `json:"directionSourceId"`
	RouteSourceID     string `json:"routeSourceId"`
}

type stopDirectionSourceIDs struct {
	StopSourceID string               `bun:"stopSourceId"`
	Directions   []DirectionSourceIDs `bun:"directions,type:json"`
}

func (r *RouteDataRepository) GetStopDirectionSourceIDs(ctx context.Context) (map[string][]DirectionSourceIDs, error) {
	var rows []stopDirectionSourceIDs
	err := r.db.NewSelect().
		TableExpr(`"stop" AS s`).
		ColumnExpr(`s."sourceId" AS "stopSourceId"`).
		ColumnExpr(`json_agg(json_build_object('directionSourceId', d."sourceId", 'routeSourceId', r."sourceId")) AS "directions"`).
		Join(`JOIN "direction" AS d ON d."id" = s."directionId"`).
		Join(`JOIN "route" AS r ON r."id" = d."routeId"`).
		Where("r.active = TRUE").
		GroupExpr(`s."sourceId"`).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}

	return lo.SliceToMap(rows, func(row stopDirectionSourceIDs) (string, []DirectionSourceIDs) {
		return row.StopSourceID, row.Directions
	}), nil
}

// DepartureTarget is one direction of a route serving a stop, with the ids on both sides of the bus API.
type DepartureTarget struct {
	StopID            uuid.UUID `bun:"stopId"`
	StopSourceID      string    `bun:"stopSourceId"`
	RouteID           uuid.UUID `bun:"routeId"`
	RouteSourceID     string    `bun:"routeSourceId"`
	DirectionID       uuid.UUID `bun:"directionId"`
	DirectionSourceID string    `bun:"directionSourceId"`
}

func (r *RouteDataRepository) GetDepartureTargets(ctx context.Context, routeIDs []uuid.UUID) ([]DepartureTarget, error) {
	if len(routeIDs) == 0 {
		return nil, nil
	}

	var targets []DepartureTarget
	err := r.db.NewSelect().
		TableExpr(`"stop" AS s`).
		ColumnExpr(`s."id" AS "stopId", s."sourceId" AS "stopSourceId"`).
		ColumnExpr(`r."id" AS "routeId", r."sourceId" AS "routeSourceId"`).
		ColumnExpr(`d."id" AS "directionId", d."sourceId" AS "directionSourceId"`).
		Join(`JOIN "direction" AS d ON d."id" = s."directionId"`).
		Join(`JOIN "route" AS r ON r."id" = d."routeId"`).
		Where("r.active = TRUE").
		Where(`r."id" IN (?)`, bun.In(routeIDs)).
		Scan(ctx, &targets)

	return targets, err
}

// GetSubscribedRouteIDs leaves out subscriptions not refreshed within activeWithin.
func (r *RouteDataRepository) GetSubscribedRouteIDs(ctx context.Context, activeWithin time.Duration) ([]uuid.UUID, error) {
	var routeIDs []uuid.UUID
	err := r.db.NewSelect().
		Model((*model.LiveDataSubscription)(nil)).
		ColumnExpr(`DISTINCT ?`, bun.Ident("routeId")).
		Where(`? >= NOW() - make_interval(secs => ?)`, bun.Ident("lastUpdatedAt"), activeWithin.Seconds()).
		Scan(ctx, &routeIDs)

	return routeIDs, err
}

func (r *RouteDataRepository) DeleteStaleSubscriptions(ctx context.Context, staleAfter time.Duration) (int64, error) {
	res, err := r.db.NewDelete().
		Model((*model.LiveDataSubscription)(nil)).
		Where(`? < NOW() - make_interval(secs => ?)`, bun.Ident("lastUpdatedAt"), staleAfter.Seconds()).
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkLiveDataAvailable leaves out routes with no subscription. The lock makes a delete of the last one
// wait, so its trigger sees the new value and clears it.
func (r *RouteDataRepository) MarkLiveDataAvailable(ctx context.Context, routeIDs []uuid.UUID) error {
	if len(routeIDs) == 0 {
		return nil
	}

	subscribed := r.db.NewSelect().
		Model((*model.LiveDataSubscription)(nil)).
		Column("routeId").
		Where("? IN (?)", bun.Ident("routeId"), bun.In(routeIDs)).
		For("KEY SHARE")
	_, err := r.db.NewUpdate().
		Model((*model.Route)(nil)).
		Set("? = TRUE", bun.Ident("liveDataAvailable")).
		Where("? IN (?)", bun.Ident("id"), subscribed).
		Where("NOT ?", bun.Ident("liveDataAvailable")).
		Exec(ctx)
	return err
}

func (r *RouteDataRepository) UpsertRoutes(ctx context.Context, routes []model.Route) (map[string]model.Route, error) {
	key := func(route model.Route) string { return route.SourceID }

	err := upsertChanged(ctx, r.db, lo.UniqBy(routes, key), upsertSpec{
		columns:  []string{"sourceId", "shortName", "longName", "lightColor", "darkColor", "isLoop"},
		conflict: []string{"shortName"},
		// A route in the feed takes the defaults of the last two columns, which make it active again.
		update: []string{"sourceId", "longName", "lightColor", "darkColor", "isLoop", "active", "deactivatedAt"},
	})
	if err != nil {
		return nil, err
	}

	active, err := r.GetActiveRoutes(ctx)
	if err != nil {
		return nil, err
	}
	return lo.PickByKeys(lo.KeyBy(active, key), lo.Map(routes, func(route model.Route, _ int) string { return key(route) })), nil
}

// SyncDirections replaces the directions of the given routes, leaving other routes untouched.
func (r *RouteDataRepository) SyncDirections(ctx context.Context, routeIDs []uuid.UUID, directions []model.Direction) (map[string]model.Direction, error) {
	if len(routeIDs) == 0 {
		return map[string]model.Direction{}, nil
	}

	return syncAll(ctx, r.db, directions,
		func(direction model.Direction) string { return direction.SourceID },
		func(direction model.Direction) uuid.UUID { return direction.ID },
		upsertSpec{
			columns:  []string{"sourceId", "routeId", "destination", "sequence", "path"},
			conflict: []string{"routeId", "destination"},
			update:   []string{"sourceId", "sequence", "path"},
		},
		whereIn("routeId", routeIDs))
}

// SyncStops replaces the stops of the given directions, leaving other directions untouched.
func (r *RouteDataRepository) SyncStops(ctx context.Context, directionIDs []uuid.UUID, stops []model.Stop) error {
	if len(directionIDs) == 0 {
		return nil
	}

	for i := range stops {
		if stops[i].Amenities == nil {
			stops[i].Amenities = []string{}
		}
	}

	_, err := syncAll(ctx, r.db, stops,
		func(stop model.Stop) string { return StopKey(stop.DirectionID, stop.SourceID) },
		func(stop model.Stop) uuid.UUID { return stop.ID },
		upsertSpec{
			columns:  []string{"directionId", "sourceId", "name", "lat", "lon", "amenities", "sequence"},
			conflict: []string{"directionId", "sourceId"},
			update:   []string{"name", "lat", "lon", "sequence"},
		},
		whereIn("directionId", directionIDs))

	return err
}

// StopKey names a stop by the pair that is unique across stops.
func StopKey(directionID uuid.UUID, sourceID string) string {
	return directionID.String() + sourceID
}

// StopRef names a stop by the route short name and stop code that GTFS uses.
type StopRef struct {
	ID             uuid.UUID `bun:"id"`
	RouteShortName string    `bun:"routeShortName"`
	StopSourceID   string    `bun:"stopSourceId"`
	IsTimepoint    bool      `bun:"isTimepoint"`
}

func (r *RouteDataRepository) GetStopRefs(ctx context.Context) ([]StopRef, error) {
	var refs []StopRef
	err := r.db.NewSelect().
		TableExpr(`"stop" AS s`).
		ColumnExpr(`s."id", s."isTimepoint"`).
		ColumnExpr(`r."shortName" AS "routeShortName", s."sourceId" AS "stopSourceId"`).
		Join(`JOIN "direction" AS d ON d."id" = s."directionId"`).
		Join(`JOIN "route" AS r ON r."id" = d."routeId"`).
		Scan(ctx, &refs)

	return refs, err
}

func (r *RouteDataRepository) SetTimepoints(ctx context.Context, stopIDs []uuid.UUID, isTimepoint bool) error {
	if len(stopIDs) == 0 {
		return nil
	}

	_, err := r.db.NewUpdate().
		Model((*model.Stop)(nil)).
		Set("? = ?", bun.Ident("isTimepoint"), isTimepoint).
		Where("? IN (?)", bun.Ident("id"), bun.In(stopIDs)).
		Exec(ctx)

	return err
}

// SyncVehicles replaces the vehicles of the given routes, leaving other routes untouched.
func (r *RouteDataRepository) SyncVehicles(ctx context.Context, routeIDs []uuid.UUID, vehicles []model.Vehicle) error {
	if len(routeIDs) == 0 {
		return nil
	}

	for i := range vehicles {
		if vehicles[i].Amenities == nil {
			vehicles[i].Amenities = []string{}
		}
	}

	_, err := syncAll(ctx, r.db, vehicles,
		func(vehicle model.Vehicle) string { return vehicle.SourceID },
		func(vehicle model.Vehicle) uuid.UUID { return vehicle.ID },
		upsertSpec{
			columns:  []string{"sourceId", "routeId", "directionId", "name", "lat", "lon", "heading", "speed", "passengers", "capacity", "amenities"},
			conflict: []string{"sourceId"},
			// seenAt takes its default, the current time, so a vehicle still in the feed always counts as changed.
			update: []string{"routeId", "directionId", "name", "lat", "lon", "heading", "speed", "passengers", "capacity", "amenities", "seenAt"},
		},
		whereIn("routeId", routeIDs))

	return err
}

// SyncAlerts replaces every stored alert with the given set.
func (r *RouteDataRepository) SyncAlerts(ctx context.Context, alerts []model.Alert) (map[string]model.Alert, error) {
	return syncAll(ctx, r.db, alerts,
		func(alert model.Alert) string { return alert.SourceID },
		func(alert model.Alert) uuid.UUID { return alert.ID },
		upsertSpec{
			columns:  []string{"sourceId", "title", "description", "timeRangeText", "dailyStartTime", "dailyEndTime", "startsAt", "endsAt"},
			conflict: []string{"sourceId"},
			update:   []string{"title", "description", "timeRangeText", "dailyStartTime", "dailyEndTime", "startsAt", "endsAt"},
		})
}

// SyncAlertDirections replaces every stored alert direction with the given set.
func (r *RouteDataRepository) SyncAlertDirections(ctx context.Context, alertDirections []model.AlertDirection) error {
	_, err := syncAll(ctx, r.db, alertDirections,
		func(ad model.AlertDirection) string { return ad.AlertID.String() + ad.DirectionID.String() },
		func(ad model.AlertDirection) uuid.UUID { return ad.ID },
		upsertSpec{
			columns:  []string{"alertId", "directionId"},
			conflict: []string{"alertId", "directionId"},
		})

	return err
}

func (r *RouteDataRepository) GetStops(ctx context.Context) ([]model.Stop, error) {
	var stops []model.Stop
	err := r.db.NewSelect().Model(&stops).Scan(ctx)

	return stops, err
}

type stopAmenities struct {
	SourceID  string   `json:"sourceId"`
	Amenities []string `json:"amenities"`
}

func (r *RouteDataRepository) UpdateStopAmenities(ctx context.Context, amenities map[string][]string) error {
	if len(amenities) == 0 {
		return nil
	}

	rows := lo.MapToSlice(amenities, func(sourceID string, names []string) stopAmenities {
		if names == nil {
			names = []string{}
		}
		return stopAmenities{SourceID: sourceID, Amenities: names}
	})

	payload, err := json.Marshal(rows)
	if err != nil {
		return err
	}

	_, err = r.db.NewUpdate().
		Model((*model.Stop)(nil)).
		TableExpr(`jsonb_to_recordset(?::jsonb) AS data("sourceId" text, "amenities" jsonb)`, string(payload)).
		Set(`"amenities" = data."amenities"`).
		Where(`"stop"."sourceId" = data."sourceId"`).
		Where(sync.Changed([]string{"amenities"}, "?TableAlias", "data")).
		Exec(ctx)

	return err
}

// SyncDepartures replaces the departures at the given stops, leaving stops that
// were not fetched this round untouched.
func (r *RouteDataRepository) SyncDepartures(ctx context.Context, stopIDs []uuid.UUID, departures []model.Departure) error {
	if len(stopIDs) == 0 {
		return nil
	}

	_, err := syncAll(ctx, r.db, departures,
		func(d model.Departure) string { return fmt.Sprint(d.StopID, d.ScheduledAt.UnixMicro()) },
		func(d model.Departure) uuid.UUID { return d.ID },
		upsertSpec{
			columns:  []string{"routeId", "stopId", "scheduledAt", "estimatedAt", "isCancelled"},
			conflict: []string{"stopId", "scheduledAt"},
			update:   []string{"estimatedAt", "isCancelled"},
		},
		whereIn("stopId", stopIDs))

	return err
}

func (r *RouteDataRepository) DeactivateInactiveRoutes(ctx context.Context, activeRoutes []string) error {
	if len(activeRoutes) == 0 {
		return nil
	}

	_, err := r.db.NewUpdate().
		Model(&model.Route{}).
		Set("active = false, ? = NOW()", bun.Ident("deactivatedAt")).
		Where("? NOT IN (?)", bun.Ident("sourceId"), bun.In(activeRoutes)).
		Where("active = TRUE").
		Exec(ctx)

	return err
}

func (r *RouteDataRepository) CleanupInactiveRoutes(ctx context.Context, inactiveDuration time.Duration) error {
	_, err := r.db.NewDelete().
		Model(&model.Route{}).
		Where("active = false AND ? < ?", bun.Ident("deactivatedAt"), time.Now().Add(-inactiveDuration)).
		Exec(ctx)

	return err
}

func (r *RouteDataRepository) CleanupSyncTombstones(ctx context.Context, inactiveDuration time.Duration) error {
	cutoff := time.Now().Add(-inactiveDuration)

	for _, table := range model.SyncTables {
		_, err := r.db.NewDelete().
			Model(table.AuditModel).
			Where("? < ?", bun.Ident("deletedAt"), cutoff).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("cleanup %s: %w", table.Audit, err)
		}
	}

	return nil
}
