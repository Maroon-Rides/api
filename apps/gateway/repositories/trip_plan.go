package repositories

import (
	"context"

	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/busapi"
	"github.com/MaroonRides/api/internal/db/model"
)

type TripPlanRepository struct {
	db     *model.DB
	busapi *busapi.Client
}

func NewTripPlanRepository(db *model.DB, client *busapi.Client) *TripPlanRepository {
	return &TripPlanRepository{db: db, busapi: client}
}

func (r *TripPlanRepository) GetTripPlan(ctx context.Context, query busapi.TripPlanQuery) (*busapi.TripPlan, error) {
	return r.busapi.GetTripPlan(ctx, query)
}

// GetRouteStops returns the stops with one of codes on a route with one of routeShortNames,
// with their direction and route loaded.
func (r *TripPlanRepository) GetRouteStops(ctx context.Context, routeShortNames, codes []string) ([]model.Stop, error) {
	return r.db.Stops.
		Join(&model.Stops.Direction).
		Join(&model.Directions.Route).
		Where(ant.In(&model.Routes.ShortName, routeShortNames...), ant.In(&model.Stops.SourceID, codes...)).
		Select(func(stop *model.Stop, direction *model.Direction, route *model.Route) model.Stop {
			stop.Direction, direction.Route = direction, route
			return *stop
		}).
		All(ctx)
}
