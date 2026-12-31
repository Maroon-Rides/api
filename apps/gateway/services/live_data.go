package services

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/bwees/gusset"
	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/internal/db/model"
)

// gusset waits 1s before the second attempt and 16s before the third, which is past the next refresh.
const refreshAttempts = 2

type LiveDataRepository interface {
	RefreshLiveDataSubscriptions(ctx context.Context, clientID uuid.UUID, routeIDs []uuid.UUID) error
	IsLiveDataAvailable(ctx context.Context, routeID uuid.UUID) (bool, error)
	GetRouteShortName(ctx context.Context, routeID uuid.UUID) (string, error)
	GetRouteVehicles(ctx context.Context, routeID uuid.UUID) ([]model.Vehicle, error)
	GetRouteDepartures(ctx context.Context, routeID uuid.UUID) ([]model.Departure, error)
}

type LiveDataService struct {
	repo      LiveDataRepository
	metrics   *metrics.WebsocketMetrics
	events    *gusset.Events
	liveRooms *gusset.LiveRooms
	gatewayID uuid.UUID

	mu sync.Mutex
	// shortNames names routes in metrics.
	shortNames map[uuid.UUID]string
}

func NewLiveDataService(repo LiveDataRepository, metrics *metrics.WebsocketMetrics, events *gusset.Events, liveRooms *gusset.LiveRooms) *LiveDataService {
	return &LiveDataService{
		repo:       repo,
		metrics:    metrics,
		events:     events,
		liveRooms:  liveRooms,
		gatewayID:  uuid.Must(uuid.NewV7()),
		shortNames: map[uuid.UUID]string{},
	}
}

func (s *LiveDataService) RegisterHandlers(h *gusset.Handlers) {
	h.Every(model.LiveDataSubscriptionRefreshInterval, s.refreshSubscriptions, gusset.HandlerOptions{Attempts: refreshAttempts})
}

func (s *LiveDataService) LiveClientJoined(ctx context.Context, routeID uuid.UUID) error {
	if err := s.storeSubscriptions(ctx, routeID); err != nil {
		return err
	}
	shortName, err := s.repo.GetRouteShortName(ctx, routeID)
	if err != nil {
		return fmt.Errorf("reading route short name: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.shortNames[routeID] = shortName
	s.metrics.RouteSubscriptions.WithLabelValues(shortName).Inc()
	s.countRouteClients(routeID)
	return nil
}

func (s *LiveDataService) LiveClientLeft(routeID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countRouteClients(routeID)
}

// countRouteClients needs mu. It runs after each join and leave, so the last call has the final number.
func (s *LiveDataService) countRouteClients(routeID uuid.UUID) {
	shortName, ok := s.shortNames[routeID]
	if !ok {
		return
	}
	if clients := s.clients(routeID); clients > 0 {
		s.metrics.RouteClients.WithLabelValues(shortName).Set(float64(clients))
		return
	}
	s.metrics.RouteClients.DeleteLabelValues(shortName)
	delete(s.shortNames, routeID)
}

func (s *LiveDataService) clients(routeID uuid.UUID) int {
	return s.liveRooms.Connections(routeID.String())
}

// CheckRoute returns an error for a route that does not exist. A refresh with one fails for every route of this gateway.
func (s *LiveDataService) CheckRoute(ctx context.Context, routeID uuid.UUID) error {
	_, err := s.repo.GetRouteShortName(ctx, routeID)
	return err
}

// FirstLiveEvents returns the events for a client that is already in the room of the route, or none if
// LiveDataAvailable sends them later.
func (s *LiveDataService) FirstLiveEvents(ctx context.Context, routeID uuid.UUID) ([]any, error) {
	available, err := s.repo.IsLiveDataAvailable(ctx, routeID)
	if err != nil {
		return nil, fmt.Errorf("checking live data availability: %w", err)
	}
	if !available {
		return nil, nil
	}

	vehicles, err := s.vehiclesEvent(ctx, routeID)
	if err != nil {
		return nil, err
	}
	departures, err := s.departuresEvent(ctx, routeID)
	if err != nil {
		return nil, err
	}
	return []any{vehicles, departures}, nil
}

func (s *LiveDataService) LiveDataAvailable(ctx context.Context, routeID uuid.UUID) error {
	if err := s.VehiclesChanged(ctx, routeID); err != nil {
		return err
	}
	return s.DeparturesChanged(ctx, routeID)
}

func (s *LiveDataService) VehiclesChanged(ctx context.Context, routeID uuid.UUID) error {
	if s.clients(routeID) == 0 {
		return nil
	}

	event, err := s.vehiclesEvent(ctx, routeID)
	if err != nil {
		return err
	}
	return s.publish(ctx, routeID, event)
}

func (s *LiveDataService) DeparturesChanged(ctx context.Context, routeID uuid.UUID) error {
	if s.clients(routeID) == 0 {
		return nil
	}

	event, err := s.departuresEvent(ctx, routeID)
	if err != nil {
		return err
	}
	return s.publish(ctx, routeID, event)
}

// publish needs no message between gateways, because each one listens to Postgres itself.
func (s *LiveDataService) publish(ctx context.Context, routeID uuid.UUID, event any) error {
	if err := s.events.Publish(ctx, event); err != nil {
		return fmt.Errorf("publishing live event: %w", err)
	}
	s.metrics.MessagesSent.Add(float64(s.clients(routeID)))
	return nil
}

func (s *LiveDataService) vehiclesEvent(ctx context.Context, routeID uuid.UUID) (dtos.RouteVehiclesV1, error) {
	vehicles, err := s.repo.GetRouteVehicles(ctx, routeID)
	if err != nil {
		return dtos.RouteVehiclesV1{}, fmt.Errorf("fetching route vehicles: %w", err)
	}

	return dtos.NewRouteVehiclesV1(routeID, vehicles), nil
}

func (s *LiveDataService) departuresEvent(ctx context.Context, routeID uuid.UUID) (dtos.RouteDeparturesV1, error) {
	departures, err := s.repo.GetRouteDepartures(ctx, routeID)
	if err != nil {
		return dtos.RouteDeparturesV1{}, fmt.Errorf("fetching route departures: %w", err)
	}

	return dtos.NewRouteDeparturesV1(routeID, departures), nil
}

func (s *LiveDataService) refreshSubscriptions(ctx context.Context) error {
	routeIDs := lo.Map(slices.Collect(maps.Keys(s.liveRooms.Occupied())), func(room string, _ int) uuid.UUID { return uuid.MustParse(room) })
	if err := s.storeSubscriptions(ctx, routeIDs...); err != nil {
		return err
	}
	s.metrics.SubscribedRoutes.Set(float64(len(routeIDs)))
	return nil
}

// storeSubscriptions is safe to repeat, so each join calls it. Only Postgres knows if a route is new, because this
// process does not see the clients of the other gateways.
func (s *LiveDataService) storeSubscriptions(ctx context.Context, routeIDs ...uuid.UUID) error {
	if err := s.repo.RefreshLiveDataSubscriptions(ctx, s.gatewayID, routeIDs); err != nil {
		return fmt.Errorf("storing live data subscriptions of gateway %s: %w", s.gatewayID, err)
	}
	return nil
}
