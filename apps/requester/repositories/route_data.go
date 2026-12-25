package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"
)

type RouteDataRepository struct {
	db *model.DB
}

func NewRouteDataRepository(db *model.DB) *RouteDataRepository {
	return &RouteDataRepository{db: db}
}

func (r *RouteDataRepository) GetActiveRoutes(ctx context.Context) ([]model.Route, error) {
	routes, err := r.db.Routes.Where(ant.Eq(&model.Routes.Active, true)).All(ctx)
	return lo.FromSlicePtr(routes), err
}

func (r *RouteDataRepository) GetRoute(ctx context.Context, routeID uuid.UUID) (model.Route, error) {
	route, err := r.db.Routes.Find(ctx, routeID)
	return lo.FromPtr(route), err
}

func (r *RouteDataRepository) GetDirections(ctx context.Context) ([]model.Direction, error) {
	directions, err := r.db.Directions.All(ctx)
	return lo.FromSlicePtr(directions), err
}

type DirectionSourceIDs struct {
	DirectionSourceID string
	RouteSourceID     string
}

func (r *RouteDataRepository) GetStopDirectionSourceIDs(ctx context.Context) (map[string][]DirectionSourceIDs, error) {
	targets, err := r.departureTargets(ctx)
	if err != nil {
		return nil, err
	}

	return lo.GroupByMap(targets, func(t DepartureTarget) (string, DirectionSourceIDs) {
		return t.StopSourceID, DirectionSourceIDs{DirectionSourceID: t.DirectionSourceID, RouteSourceID: t.RouteSourceID}
	}), nil
}

// DepartureTarget is one direction of a route serving a stop, with the ids on both sides of the bus API.
type DepartureTarget struct {
	StopID            uuid.UUID
	StopSourceID      string
	RouteID           uuid.UUID
	RouteSourceID     string
	DirectionID       uuid.UUID
	DirectionSourceID string
}

var departureTargetFields = ant.Fields[DepartureTarget]()

func (r *RouteDataRepository) GetDepartureTargets(ctx context.Context, routeIDs []uuid.UUID) ([]DepartureTarget, error) {
	if len(routeIDs) == 0 {
		return nil, nil
	}
	return r.departureTargets(ctx, ant.In(&model.Routes.ID, routeIDs...))
}

// departureTargets reads the stops of the active routes that meet conds.
func (r *RouteDataRepository) departureTargets(ctx context.Context, conds ...ant.Cond) ([]DepartureTarget, error) {
	stops := r.db.Stops.
		Join(&model.Stops.Direction).
		Join(&model.Directions.Route).
		Where(ant.Eq(&model.Routes.Active, true)).
		Where(conds...)

	return ant.Project[DepartureTarget](stops,
		ant.Into(&departureTargetFields.StopID, &model.Stops.ID),
		ant.Into(&departureTargetFields.StopSourceID, &model.Stops.SourceID),
		ant.Into(&departureTargetFields.RouteID, &model.Routes.ID),
		ant.Into(&departureTargetFields.RouteSourceID, &model.Routes.SourceID),
		ant.Into(&departureTargetFields.DirectionID, &model.Directions.ID),
		ant.Into(&departureTargetFields.DirectionSourceID, &model.Directions.SourceID),
	).All(ctx)
}

// staleSubscription matches the subscriptions not refreshed within staleAfter, on the clock of the database.
func staleSubscription(staleAfter time.Duration) ant.Cond {
	return ant.Col(&model.LiveDataSubscriptions.LastUpdatedAt).
		LtExpr(ant.SQL[time.Time]("NOW() - make_interval(secs => ?)", staleAfter.Seconds()))
}

// GetSubscribedRouteIDs leaves out subscriptions not refreshed within staleAfter.
func (r *RouteDataRepository) GetSubscribedRouteIDs(ctx context.Context, staleAfter time.Duration) ([]uuid.UUID, error) {
	fresh := r.db.LiveDataSubscriptions.Where(ant.Not(staleSubscription(staleAfter)))
	return ant.Pluck(ctx, fresh.Distinct(), &model.LiveDataSubscriptions.RouteID)
}

func (r *RouteDataRepository) DeleteStaleSubscriptions(ctx context.Context, staleAfter time.Duration) (int64, error) {
	return r.db.LiveDataSubscriptions.Where(staleSubscription(staleAfter)).Delete(ctx)
}

func (r *RouteDataRepository) MarkDeparturesSynced(ctx context.Context, routeIDs []uuid.UUID) error {
	_, err := r.db.Routes.
		Where(ant.In(&model.Routes.ID, routeIDs...)).
		Update(ctx, ant.SetExpr(&model.Routes.DeparturesSyncedAt, ant.SQL[*time.Time]("NOW()")))
	return err
}

func (r *RouteDataRepository) UpsertRoutes(ctx context.Context, routes []model.Route) (map[string]model.Route, error) {
	key := func(route model.Route) string { return route.SourceID }

	_, err := r.db.Routes.InsertMany(ctx, ant.Pointers(lo.UniqBy(routes, key)), ant.WithConflict(
		ant.OnConflict(&model.Routes.ShortName).
			DoUpdate(
				ant.F(&model.Routes.SourceID),
				ant.F(&model.Routes.LongName),
				ant.F(&model.Routes.LightColor),
				ant.F(&model.Routes.DarkColor),
				ant.F(&model.Routes.IsLoop),
			).
			// A route in the feed is active again.
			Set(ant.Set(&model.Routes.Active, true), ant.Set(&model.Routes.DeactivatedAt, nil)),
	))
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
		func(direction *model.Direction) *uuid.UUID { return &direction.ID },
		ant.OnConflict(&model.Directions.RouteID).And(ant.F(&model.Directions.Destination)).
			DoUpdate(
				ant.F(&model.Directions.SourceID),
				ant.F(&model.Directions.Sequence),
				ant.F(&model.Directions.Path),
			),
		ant.In(&model.Directions.RouteID, routeIDs...))
}

// SyncStops replaces the stops of the given directions, leaving other directions untouched.
func (r *RouteDataRepository) SyncStops(ctx context.Context, directionIDs []uuid.UUID, stops []model.Stop) error {
	if len(directionIDs) == 0 {
		return nil
	}

	_, err := syncAll(ctx, r.db, stops,
		func(stop model.Stop) string { return StopKey(stop.DirectionID, stop.SourceID) },
		func(stop *model.Stop) *uuid.UUID { return &stop.ID },
		ant.OnConflict(&model.Stops.DirectionID).And(ant.F(&model.Stops.SourceID)).
			DoUpdate(
				ant.F(&model.Stops.Name),
				ant.F(&model.Stops.Lat),
				ant.F(&model.Stops.Lon),
				ant.F(&model.Stops.Sequence),
			),
		ant.In(&model.Stops.DirectionID, directionIDs...))

	return err
}

// StopKey names a stop by the pair that is unique across stops.
func StopKey(directionID uuid.UUID, sourceID string) string {
	return directionID.String() + sourceID
}

// StopRef names a stop by the route short name and stop code that GTFS uses.
type StopRef struct {
	ID             uuid.UUID
	RouteShortName string
	StopSourceID   string
	IsTimepoint    bool
}

var stopRefFields = ant.Fields[StopRef]()

func (r *RouteDataRepository) GetStopRefs(ctx context.Context) ([]StopRef, error) {
	stops := r.db.Stops.Join(&model.Stops.Direction).Join(&model.Directions.Route)

	return ant.Project[StopRef](stops,
		ant.Into(&stopRefFields.ID, &model.Stops.ID),
		ant.Into(&stopRefFields.RouteShortName, &model.Routes.ShortName),
		ant.Into(&stopRefFields.StopSourceID, &model.Stops.SourceID),
		ant.Into(&stopRefFields.IsTimepoint, &model.Stops.IsTimepoint),
	).All(ctx)
}

func (r *RouteDataRepository) SetTimepoints(ctx context.Context, stopIDs []uuid.UUID, isTimepoint bool) error {
	_, err := r.db.Stops.
		Where(ant.In(&model.Stops.ID, stopIDs...)).
		Update(ctx, ant.Set(&model.Stops.IsTimepoint, isTimepoint))
	return err
}

// SyncVehicles replaces the vehicles of the given routes, leaving other routes untouched.
func (r *RouteDataRepository) SyncVehicles(ctx context.Context, routeIDs []uuid.UUID, vehicles []model.Vehicle) error {
	if len(routeIDs) == 0 {
		return nil
	}

	_, err := syncAll(ctx, r.db, vehicles,
		func(vehicle model.Vehicle) string { return vehicle.SourceID },
		func(vehicle *model.Vehicle) *uuid.UUID { return &vehicle.ID },
		ant.OnConflict(&model.Vehicles.SourceID).
			DoUpdate(
				ant.F(&model.Vehicles.RouteID),
				ant.F(&model.Vehicles.DirectionID),
				ant.F(&model.Vehicles.Name),
				ant.F(&model.Vehicles.Lat),
				ant.F(&model.Vehicles.Lon),
				ant.F(&model.Vehicles.Heading),
				ant.F(&model.Vehicles.Speed),
				ant.F(&model.Vehicles.Passengers),
				ant.F(&model.Vehicles.Capacity),
				ant.F(&model.Vehicles.Amenities),
			).
			// A vehicle still in the feed is seen now, also when it did not move.
			Set(ant.SetExpr(&model.Vehicles.SeenAt, ant.SQL[time.Time]("clock_timestamp()"))),
		ant.In(&model.Vehicles.RouteID, routeIDs...))

	return err
}

// SyncAlerts replaces every stored alert with the given set.
func (r *RouteDataRepository) SyncAlerts(ctx context.Context, alerts []model.Alert) (map[string]model.Alert, error) {
	return syncAll(ctx, r.db, alerts,
		func(alert model.Alert) string { return alert.SourceID },
		func(alert *model.Alert) *uuid.UUID { return &alert.ID },
		ant.OnConflict(&model.Alerts.SourceID).
			DoUpdate(
				ant.F(&model.Alerts.Title),
				ant.F(&model.Alerts.Description),
				ant.F(&model.Alerts.TimeRangeText),
				ant.F(&model.Alerts.DailyStartTime),
				ant.F(&model.Alerts.DailyEndTime),
				ant.F(&model.Alerts.StartsAt),
				ant.F(&model.Alerts.EndsAt),
			))
}

// SyncAlertDirections replaces every stored alert direction with the given set.
func (r *RouteDataRepository) SyncAlertDirections(ctx context.Context, alertDirections []model.AlertDirection) error {
	_, err := syncAll(ctx, r.db, alertDirections,
		func(ad model.AlertDirection) string { return ad.AlertID.String() + ad.DirectionID.String() },
		func(ad *model.AlertDirection) *uuid.UUID { return &ad.ID },
		ant.OnConflict(&model.AlertDirections.AlertID).And(ant.F(&model.AlertDirections.DirectionID)).DoNothing())

	return err
}

func (r *RouteDataRepository) GetStops(ctx context.Context) ([]model.Stop, error) {
	stops, err := r.db.Stops.All(ctx)
	return lo.FromSlicePtr(stops), err
}

func (r *RouteDataRepository) UpdateStopAmenities(ctx context.Context, amenities map[string][]string) error {
	stops, err := r.db.Stops.Where(ant.In(&model.Stops.SourceID, lo.Keys(amenities)...)).All(ctx)
	if err != nil {
		return err
	}
	for _, stop := range stops {
		stop.Amenities = amenities[stop.SourceID]
	}
	_, err = r.db.Stops.UpdateMany(ctx, stops, ant.F(&model.Stops.Amenities))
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
		func(d *model.Departure) *uuid.UUID { return &d.ID },
		ant.OnConflict(&model.Departures.StopID).And(ant.F(&model.Departures.ScheduledAt)).
			DoUpdate(
				ant.F(&model.Departures.EstimatedAt),
				ant.F(&model.Departures.IsCancelled),
			),
		ant.In(&model.Departures.StopID, stopIDs...))

	return err
}

func (r *RouteDataRepository) DeactivateInactiveRoutes(ctx context.Context, activeRoutes []string) error {
	if len(activeRoutes) == 0 {
		return nil
	}

	_, err := r.db.Routes.
		Where(ant.NotIn(&model.Routes.SourceID, activeRoutes...), ant.Eq(&model.Routes.Active, true)).
		Update(ctx,
			ant.Set(&model.Routes.Active, false),
			ant.SetExpr(&model.Routes.DeactivatedAt, ant.SQL[*time.Time]("NOW()")))
	return err
}

func (r *RouteDataRepository) CleanupInactiveRoutes(ctx context.Context, inactiveDuration time.Duration) error {
	cutoff := time.Now().Add(-inactiveDuration)

	_, err := r.db.Routes.
		Where(ant.Eq(&model.Routes.Active, false), ant.Lt(&model.Routes.DeactivatedAt, &cutoff)).
		Delete(ctx)
	return err
}

func (r *RouteDataRepository) CleanupSyncTombstones(ctx context.Context, inactiveDuration time.Duration) error {
	cutoff := time.Now().Add(-inactiveDuration)

	for _, table := range model.SyncTables {
		statement := fmt.Sprintf(`DELETE FROM %q WHERE "deletedAt" < ?`, table.Audit)
		if _, err := ant.Raw[any](r.db, statement, cutoff).Exec(ctx); err != nil {
			return fmt.Errorf("cleanup %s: %w", table.Audit, err)
		}
	}

	return nil
}
