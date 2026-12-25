package services

import (
	"context"
	"fmt"
	"log/slog"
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

type WebsocketClient interface {
	Send(message any) error
}

// WebsocketService sends live data to the websocket clients of /api/ws, and to the Socket.IO clients of /api/live.
type WebsocketService struct {
	repo      LiveDataRepository
	metrics   *metrics.WebsocketMetrics
	events    *gusset.Events
	liveRooms *gusset.LiveRooms
	gatewayID uuid.UUID

	mu           sync.Mutex
	routes       map[uuid.UUID][]WebsocketClient
	clientRoutes map[WebsocketClient]uuid.UUID
	// routeLabels names routes in metrics. A short name is kept for good; the
	// fallback ID is dropped once the route has no clients, so the lookup is retried.
	routeLabels map[uuid.UUID]string

	// refreshMu runs subscription writes one at a time, since two that lock the same rows in different orders deadlock.
	refreshMu sync.Mutex
	// storedRoutes are the routes of the last subscription write.
	storedRoutes []uuid.UUID
}

func NewWebsocketService(repo LiveDataRepository, metrics *metrics.WebsocketMetrics, events *gusset.Events, liveRooms *gusset.LiveRooms) *WebsocketService {
	return &WebsocketService{
		repo:         repo,
		metrics:      metrics,
		events:       events,
		liveRooms:    liveRooms,
		gatewayID:    uuid.Must(uuid.NewV7()),
		routes:       map[uuid.UUID][]WebsocketClient{},
		clientRoutes: map[WebsocketClient]uuid.UUID{},
		routeLabels:  map[uuid.UUID]string{},
	}
}

func (s *WebsocketService) RegisterHandlers(h *gusset.Handlers) {
	h.Every(model.LiveDataSubscriptionRefreshInterval, s.refreshSubscriptions, gusset.HandlerOptions{Attempts: refreshAttempts})
}

func (s *WebsocketService) ClientConnected(clientID uuid.UUID) {
	slog.Info("Websocket client connected", "id", clientID)
	s.metrics.Clients.Inc()
}

func (s *WebsocketService) ClientDisconnected(clientID uuid.UUID, client WebsocketClient, reason string) {
	slog.Info("Websocket client disconnected", "id", clientID, "reason", reason)
	s.metrics.Clients.Dec()
	s.Unsubscribe(client)
}

// Subscribe moves the client to routeID, leaving any route it was on.
// A client joining a route with fresh data gets it straight away;
// any other client gets the data from LiveDataAvailable.
func (s *WebsocketService) Subscribe(ctx context.Context, client WebsocketClient, routeID uuid.UUID) error {
	joined, isFirst := s.join(client, routeID, s.routeLabel(ctx, routeID))
	if !joined {
		return nil
	}

	if isFirst {
		if err := s.refreshSubscriptions(ctx); err != nil {
			s.mu.Lock()
			s.remove(client)
			s.mu.Unlock()
			return err
		}
	}

	s.sendIfAvailable(ctx, client, routeID)
	return nil
}

// join reports whether the client moved onto routeID, and whether it is the first client there.
func (s *WebsocketService) join(client WebsocketClient, routeID uuid.UUID, label string) (joined, isFirst bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if current, ok := s.clientRoutes[client]; ok && current == routeID {
		return false, false
	}
	s.remove(client)

	s.routes[routeID] = append(s.routes[routeID], client)
	s.clientRoutes[client] = routeID
	s.countSubscription(routeID, label)
	return true, len(s.routes[routeID]) == 1
}

// countSubscription needs mu.
func (s *WebsocketService) countSubscription(routeID uuid.UUID, label string) {
	if _, ok := s.routeLabels[routeID]; !ok {
		s.routeLabels[routeID] = label
	}
	s.metrics.RouteSubscriptions.WithLabelValues(s.routeLabels[routeID]).Inc()
	s.countRouteClients(routeID)
}

// countRouteClients needs mu. It runs after each join and leave, so the last call has the final number.
func (s *WebsocketService) countRouteClients(routeID uuid.UUID) {
	label := s.routeLabels[routeID]
	if clients := len(s.routes[routeID]) + s.liveClients(routeID); clients > 0 {
		s.metrics.RouteClients.WithLabelValues(label).Set(float64(clients))
		return
	}
	s.metrics.RouteClients.DeleteLabelValues(label)
	if label == routeID.String() {
		delete(s.routeLabels, routeID)
	}
}

func (s *WebsocketService) liveClients(routeID uuid.UUID) int {
	return s.liveRooms.Connections(routeID.String())
}

func (s *WebsocketService) LiveClientJoined(ctx context.Context, routeID uuid.UUID) {
	label := s.routeLabel(ctx, routeID)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.countSubscription(routeID, label)
}

func (s *WebsocketService) LiveClientLeft(_ context.Context, routeID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countRouteClients(routeID)
}

// CheckRoute returns an error for a route that does not exist. A subscription to one fails the write for every route of this gateway.
func (s *WebsocketService) CheckRoute(ctx context.Context, routeID uuid.UUID) error {
	_, err := s.repo.GetRouteShortName(ctx, routeID)
	return err
}

// SubscribeLiveClient returns the first events for a client that is already in the room of the route, or none
// if LiveDataAvailable sends them later.
func (s *WebsocketService) SubscribeLiveClient(ctx context.Context, routeID uuid.UUID) ([]dtos.LiveEvent, error) {
	if err := s.ensureSubscription(ctx, routeID); err != nil {
		return nil, err
	}

	available, err := s.repo.IsLiveDataAvailable(ctx, routeID)
	if err != nil {
		return nil, fmt.Errorf("checking live data availability: %w", err)
	}
	if !available {
		return nil, nil
	}
	return s.liveEvents(ctx, routeID)
}

// ensureSubscription does not ask if the client is the first one on the route, because two clients that join together
// each see the other. It asks if the last write had the route, and refreshMu makes the second client wait for that write.
func (s *WebsocketService) ensureSubscription(ctx context.Context, routeID uuid.UUID) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	if slices.Contains(s.storedRoutes, routeID) {
		return nil
	}
	return s.storeSubscriptions(ctx)
}

// routeLabel falls back to the route ID when the short name cannot be read.
func (s *WebsocketService) routeLabel(ctx context.Context, routeID uuid.UUID) string {
	s.mu.Lock()
	label, ok := s.routeLabels[routeID]
	s.mu.Unlock()
	if ok {
		return label
	}

	shortName, err := s.repo.GetRouteShortName(ctx, routeID)
	if err != nil {
		slog.Warn("Failed to read route short name", "routeId", routeID, "error", err)
		return routeID.String()
	}
	return shortName
}

func (s *WebsocketService) sendIfAvailable(ctx context.Context, client WebsocketClient, routeID uuid.UUID) {
	available, err := s.repo.IsLiveDataAvailable(ctx, routeID)
	if err != nil {
		slog.Error("Failed to check live data availability", "routeId", routeID, "error", err)
		return
	}
	if !available {
		return
	}

	events, err := s.liveEvents(ctx, routeID)
	if err != nil {
		slog.Error("Failed to read live data", "routeId", routeID, "error", err)
		return
	}

	for _, event := range events {
		s.send(client, routeID, event.WebsocketMessage())
	}
}

func (s *WebsocketService) send(client WebsocketClient, routeID uuid.UUID, message any) {
	if err := client.Send(message); err != nil {
		s.metrics.SendFailures.Inc()
		slog.Warn("Failed to send websocket message", "routeId", routeID, "error", err)
		return
	}
	s.metrics.MessagesSent.Inc()
}

// Unsubscribe leaves the stored subscription to go stale.
func (s *WebsocketService) Unsubscribe(client WebsocketClient) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.remove(client)
}

func (s *WebsocketService) Broadcast(routeID uuid.UUID, message any) {
	s.mu.Lock()
	clients := slices.Clone(s.routes[routeID])
	s.mu.Unlock()

	for _, client := range clients {
		s.send(client, routeID, message)
	}
}

func (s *WebsocketService) LiveDataAvailable(ctx context.Context, routeID uuid.UUID) error {
	if !s.hasClients(routeID) {
		return nil
	}

	events, err := s.liveEvents(ctx, routeID)
	if err != nil {
		return err
	}

	return s.publish(ctx, routeID, events...)
}

// publish needs no message between gateways, because each one listens to Postgres itself.
func (s *WebsocketService) publish(ctx context.Context, routeID uuid.UUID, events ...dtos.LiveEvent) error {
	for _, event := range events {
		s.Broadcast(routeID, event.WebsocketMessage())
		if err := s.events.Publish(ctx, event); err != nil {
			return fmt.Errorf("publishing live event: %w", err)
		}
		s.metrics.MessagesSent.Add(float64(s.liveClients(routeID)))
	}
	return nil
}

func (s *WebsocketService) VehiclesChanged(ctx context.Context, routeID uuid.UUID) error {
	if !s.hasClients(routeID) {
		return nil
	}

	event, err := s.vehiclesEvent(ctx, routeID)
	if err != nil {
		return err
	}

	return s.publish(ctx, routeID, event)
}

func (s *WebsocketService) DeparturesChanged(ctx context.Context, routeID uuid.UUID) error {
	if !s.hasClients(routeID) {
		return nil
	}

	event, err := s.departuresEvent(ctx, routeID)
	if err != nil {
		return err
	}

	return s.publish(ctx, routeID, event)
}

func (s *WebsocketService) liveEvents(ctx context.Context, routeID uuid.UUID) ([]dtos.LiveEvent, error) {
	vehicles, err := s.vehiclesEvent(ctx, routeID)
	if err != nil {
		return nil, err
	}

	departures, err := s.departuresEvent(ctx, routeID)
	if err != nil {
		return nil, err
	}

	return []dtos.LiveEvent{vehicles, departures}, nil
}

func (s *WebsocketService) vehiclesEvent(ctx context.Context, routeID uuid.UUID) (dtos.RouteVehiclesV1, error) {
	vehicles, err := s.repo.GetRouteVehicles(ctx, routeID)
	if err != nil {
		return dtos.RouteVehiclesV1{}, fmt.Errorf("fetching route vehicles: %w", err)
	}

	return dtos.NewRouteVehiclesV1(routeID, vehicles), nil
}

func (s *WebsocketService) departuresEvent(ctx context.Context, routeID uuid.UUID) (dtos.RouteDeparturesV1, error) {
	departures, err := s.repo.GetRouteDepartures(ctx, routeID)
	if err != nil {
		return dtos.RouteDeparturesV1{}, fmt.Errorf("fetching route departures: %w", err)
	}

	return dtos.NewRouteDeparturesV1(routeID, departures), nil
}

func (s *WebsocketService) hasClients(routeID uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.routes[routeID]) > 0 || s.liveClients(routeID) > 0
}

func (s *WebsocketService) refreshSubscriptions(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	return s.storeSubscriptions(ctx)
}

// storeSubscriptions needs refreshMu.
func (s *WebsocketService) storeSubscriptions(ctx context.Context) error {
	routeIDs := s.subscribedRoutes()
	s.storedRoutes = nil
	if err := s.repo.RefreshLiveDataSubscriptions(ctx, s.gatewayID, routeIDs); err != nil {
		return fmt.Errorf("refreshing live data subscriptions of gateway %s: %w", s.gatewayID, err)
	}
	s.storedRoutes = routeIDs
	s.metrics.SubscribedRoutes.Set(float64(len(routeIDs)))
	return nil
}

func (s *WebsocketService) subscribedRoutes() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()

	liveRoutes := lo.Map(slices.Collect(maps.Keys(s.liveRooms.Occupied())), func(room string, _ int) uuid.UUID { return uuid.MustParse(room) })
	return lo.Union(slices.Collect(maps.Keys(s.routes)), liveRoutes)
}

func (s *WebsocketService) remove(client WebsocketClient) {
	routeID, ok := s.clientRoutes[client]
	if !ok {
		return
	}
	delete(s.clientRoutes, client)

	s.routes[routeID] = slices.DeleteFunc(s.routes[routeID], func(c WebsocketClient) bool { return c == client })
	if len(s.routes[routeID]) == 0 {
		delete(s.routes, routeID)
	}
	s.countRouteClients(routeID)
}
