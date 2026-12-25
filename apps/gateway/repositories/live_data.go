package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/bwees/gusset/apperr"
	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
)

type LiveDataRepository struct {
	db *model.DB
}

func NewLiveDataRepository(db *model.DB) *LiveDataRepository {
	return &LiveDataRepository{db: db}
}

// RefreshLiveDataSubscriptions adds or refreshes clientID's subscription to each route.
// A route left out keeps its row until it goes stale.
func (r *LiveDataRepository) RefreshLiveDataSubscriptions(ctx context.Context, clientID uuid.UUID, routeIDs []uuid.UUID) error {
	subscriptions := lo.Map(routeIDs, func(routeID uuid.UUID, _ int) *model.LiveDataSubscription {
		return &model.LiveDataSubscription{RouteID: routeID, ClientID: clientID}
	})
	_, err := r.db.LiveDataSubscriptions.InsertMany(ctx, subscriptions, ant.WithConflict(
		ant.OnConflict(&model.LiveDataSubscriptions.RouteID).And(ant.F(&model.LiveDataSubscriptions.ClientID)).
			Set(ant.SetExpr(&model.LiveDataSubscriptions.LastUpdatedAt, ant.SQL[time.Time]("NOW()"))),
	))
	return err
}

func (r *LiveDataRepository) IsLiveDataAvailable(ctx context.Context, routeID uuid.UUID) (bool, error) {
	route, err := r.db.Routes.Column(&model.Routes.DeparturesSyncedAt).Find(ctx, routeID)
	if err != nil {
		return false, err
	}
	return route.HasFreshDepartures(), nil
}

func (r *LiveDataRepository) GetRouteShortName(ctx context.Context, routeID uuid.UUID) (string, error) {
	route, err := r.db.Routes.Column(&model.Routes.ShortName).Find(ctx, routeID)
	if errors.Is(err, ant.ErrNotFound) {
		return "", apperr.NotFound("there is no route %s", routeID)
	}
	if err != nil {
		return "", err
	}
	return route.ShortName, nil
}

func (r *LiveDataRepository) GetRouteVehicles(ctx context.Context, routeID uuid.UUID) ([]model.Vehicle, error) {
	vehicles, err := r.db.Vehicles.
		Where(ant.Eq(&model.Vehicles.RouteID, routeID)).
		OrderBy(&model.Vehicles.Name).
		All(ctx)
	return lo.FromSlicePtr(vehicles), err
}

func (r *LiveDataRepository) GetRouteDepartures(ctx context.Context, routeID uuid.UUID) ([]model.Departure, error) {
	departures, err := r.db.Departures.
		Where(ant.Eq(&model.Departures.RouteID, routeID)).
		OrderBy(&model.Departures.StopID).
		ThenBy(&model.Departures.ScheduledAt).
		All(ctx)
	return lo.FromSlicePtr(departures), err
}
