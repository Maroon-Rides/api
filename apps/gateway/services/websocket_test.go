package services_test

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
	"github.com/MaroonRides/api/internal/db/model"
)

type fakeSubscriptionRepo struct {
	routes     []uuid.UUID
	syncs      int
	syncErr    error
	vehicles   []model.Vehicle
	departures []model.Departure
	reads      []uuid.UUID
	available  bool
	shortNames map[uuid.UUID]string
	nameReads  []uuid.UUID
}

func (r *fakeSubscriptionRepo) IsLiveDataAvailable(_ context.Context, _ uuid.UUID) (bool, error) {
	return r.available, nil
}

func (r *fakeSubscriptionRepo) GetRouteShortName(_ context.Context, routeID uuid.UUID) (string, error) {
	r.nameReads = append(r.nameReads, routeID)
	shortName, ok := r.shortNames[routeID]
	if !ok {
		return "", errors.New("no such route")
	}
	return shortName, nil
}

func (r *fakeSubscriptionRepo) GetRouteVehicles(_ context.Context, routeID uuid.UUID) ([]model.Vehicle, error) {
	r.reads = append(r.reads, routeID)
	return r.vehicles, nil
}

func (r *fakeSubscriptionRepo) GetRouteDepartures(_ context.Context, routeID uuid.UUID) ([]model.Departure, error) {
	r.reads = append(r.reads, routeID)
	return r.departures, nil
}

func (r *fakeSubscriptionRepo) RefreshLiveDataSubscriptions(_ context.Context, _ uuid.UUID, routeIDs []uuid.UUID) error {
	r.syncs++
	if r.syncErr != nil {
		return r.syncErr
	}
	r.routes = routeIDs
	return nil
}

// blockingSubscriptionRepo holds every subscription write until release is closed.
type blockingSubscriptionRepo struct {
	fakeSubscriptionRepo
	writing chan struct{}
	release chan struct{}
}

func (r *blockingSubscriptionRepo) RefreshLiveDataSubscriptions(_ context.Context, _ uuid.UUID, _ []uuid.UUID) error {
	r.writing <- struct{}{}
	<-r.release
	return nil
}

type fakeClient struct {
	received []any
}

func (c *fakeClient) Send(message any) error {
	c.received = append(c.received, message)
	return nil
}

func newWebsocketService(repo services.LiveDataRepository, registry *prometheus.Registry) *services.WebsocketService {
	app := gussettest.New(GinkgoTB(), func(struct{}) gusset.App { return gusset.App{} })
	return services.NewWebsocketService(repo, metrics.NewWebsocketMetrics(registry), app.Get[*gusset.Events](), app.Get[*gusset.LiveRooms]())
}

var _ = Describe("WebsocketService", Label("unit"), func() {
	var (
		ctx      = context.Background()
		repo     *fakeSubscriptionRepo
		registry *prometheus.Registry
		svc      *services.WebsocketService
		routeA   uuid.UUID
		routeB   uuid.UUID
	)

	BeforeEach(func() {
		routeA, routeB = newV7(), newV7()
		repo = &fakeSubscriptionRepo{shortNames: map[uuid.UUID]string{routeA: "01", routeB: "12"}}
		registry = prometheus.NewRegistry()
		svc = newWebsocketService(repo, registry)
	})

	expectMetrics := func(expected string, names ...string) {
		ExpectWithOffset(1, testutil.GatherAndCompare(registry, strings.NewReader(expected), names...)).To(Succeed())
	}

	It("counts clients and subscriptions per route by short name", func() {
		first, second := &fakeClient{}, &fakeClient{}

		Expect(svc.Subscribe(ctx, first, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeB)).To(Succeed())

		expectMetrics(`
# HELP gateway_websocket_route_clients Websocket clients subscribed, by route.
# TYPE gateway_websocket_route_clients gauge
gateway_websocket_route_clients{route="01"} 1
gateway_websocket_route_clients{route="12"} 1
# HELP gateway_websocket_route_subscriptions_total Websocket subscriptions made, by route.
# TYPE gateway_websocket_route_subscriptions_total counter
gateway_websocket_route_subscriptions_total{route="01"} 2
gateway_websocket_route_subscriptions_total{route="12"} 1
`, "gateway_websocket_route_clients", "gateway_websocket_route_subscriptions_total")
	})

	It("drops a route's client count once its last client leaves", func() {
		first, second := &fakeClient{}, &fakeClient{}
		Expect(svc.Subscribe(ctx, first, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeB)).To(Succeed())

		svc.ClientDisconnected(newV7(), first, "closed")

		expectMetrics(`
# HELP gateway_websocket_route_clients Websocket clients subscribed, by route.
# TYPE gateway_websocket_route_clients gauge
gateway_websocket_route_clients{route="12"} 1
`, "gateway_websocket_route_clients")
	})

	It("reads a route's short name once", func() {
		client := &fakeClient{}
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())
		svc.Unsubscribe(client)
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		Expect(repo.nameReads).To(Equal([]uuid.UUID{routeA}))
	})

	It("labels a route by its ID until its short name can be read", func() {
		delete(repo.shortNames, routeA)
		client := &fakeClient{}
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		expectMetrics(fmt.Sprintf(`
# HELP gateway_websocket_route_clients Websocket clients subscribed, by route.
# TYPE gateway_websocket_route_clients gauge
gateway_websocket_route_clients{route=%q} 1
`, routeA.String()), "gateway_websocket_route_clients")

		svc.Unsubscribe(client)
		repo.shortNames[routeA] = "01"
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		expectMetrics(`
# HELP gateway_websocket_route_clients Websocket clients subscribed, by route.
# TYPE gateway_websocket_route_clients gauge
gateway_websocket_route_clients{route="01"} 1
`, "gateway_websocket_route_clients")
	})

	It("stores the subscription for each client that joins a route", func() {
		first, second := &fakeClient{}, &fakeClient{}

		Expect(svc.Subscribe(ctx, first, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeA)).To(Succeed())
		Expect(repo.syncs).To(Equal(2))
		Expect(repo.routes).To(Equal([]uuid.UUID{routeA}))

		svc.Unsubscribe(first)
		svc.ClientDisconnected(newV7(), second, "closed")
		Expect(repo.syncs).To(Equal(2))
	})

	It("serves clients while a subscription is being stored", func() {
		blocking := &blockingSubscriptionRepo{writing: make(chan struct{}), release: make(chan struct{})}
		svc := newWebsocketService(blocking, prometheus.NewRegistry())
		client := &fakeClient{}

		subscribed := make(chan error)
		go func() { subscribed <- svc.Subscribe(ctx, client, routeA) }()
		<-blocking.writing

		svc.Broadcast(routeA, "a")
		Expect(client.received).To(Equal([]any{"a"}))

		close(blocking.release)
		Expect(<-subscribed).To(Succeed())
	})

	It("moves a client to the new route on a second subscribe", func() {
		client := &fakeClient{}
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, client, routeB)).To(Succeed())
		Expect(repo.routes).To(Equal([]uuid.UUID{routeB}))

		svc.Broadcast(routeA, "a")
		svc.Broadcast(routeB, "b")
		Expect(client.received).To(Equal([]any{"b"}))
	})

	It("drops each client whose subscription cannot be stored", func() {
		repo.syncErr = errors.New("no such route")
		first, second := &fakeClient{}, &fakeClient{}

		Expect(svc.Subscribe(ctx, first, routeA)).NotTo(Succeed())
		Expect(svc.Subscribe(ctx, second, routeA)).NotTo(Succeed())
		svc.Broadcast(routeA, "a")
		Expect(first.received).To(BeEmpty())
		Expect(second.received).To(BeEmpty())
	})

	It("sends a route's vehicles to its subscribers only", func() {
		onA, onB := &fakeClient{}, &fakeClient{}
		Expect(svc.Subscribe(ctx, onA, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, onB, routeB)).To(Succeed())
		repo.vehicles = []model.Vehicle{{ID: newV7(), RouteID: routeA, Name: "101"}}

		Expect(svc.VehiclesChanged(ctx, routeA)).To(Succeed())

		Expect(onA.received).To(Equal([]any{dtos.NewRouteVehiclesV1(routeA, repo.vehicles).WebsocketMessage()}))
		Expect(onB.received).To(BeEmpty())
	})

	It("sends a route's departures to its subscribers", func() {
		client := &fakeClient{}
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())
		repo.departures = []model.Departure{{ID: newV7(), RouteID: routeA}}

		Expect(svc.DeparturesChanged(ctx, routeA)).To(Succeed())

		Expect(client.received).To(Equal([]any{dtos.NewRouteDeparturesV1(routeA, repo.departures).WebsocketMessage()}))
	})

	It("skips the read when no client is on the route", func() {
		Expect(svc.VehiclesChanged(ctx, routeA)).To(Succeed())
		Expect(svc.DeparturesChanged(ctx, routeA)).To(Succeed())
		Expect(svc.LiveDataAvailable(ctx, routeA)).To(Succeed())
		Expect(repo.reads).To(BeEmpty())
	})

	It("sends live data on subscribe once the route's first fetch finished", func() {
		repo.available = true
		repo.vehicles = []model.Vehicle{{ID: newV7(), RouteID: routeA, Name: "101"}}
		repo.departures = []model.Departure{{ID: newV7(), RouteID: routeA}}
		client := &fakeClient{}

		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		Expect(client.received).To(Equal([]any{
			dtos.NewRouteVehiclesV1(routeA, repo.vehicles).WebsocketMessage(),
			dtos.NewRouteDeparturesV1(routeA, repo.departures).WebsocketMessage(),
		}))
	})

	It("sends nothing on subscribe before the route's first fetch finished", func() {
		client := &fakeClient{}

		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		Expect(client.received).To(BeEmpty())
		Expect(repo.reads).To(BeEmpty())
	})

	It("sends nothing when a client resubscribes to its current route", func() {
		client := &fakeClient{}
		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())
		repo.available = true

		Expect(svc.Subscribe(ctx, client, routeA)).To(Succeed())

		Expect(client.received).To(BeEmpty())
	})

	It("sends live data to every client on the route when it becomes available", func() {
		first, second := &fakeClient{}, &fakeClient{}
		Expect(svc.Subscribe(ctx, first, routeA)).To(Succeed())
		Expect(svc.Subscribe(ctx, second, routeA)).To(Succeed())
		repo.vehicles = []model.Vehicle{{ID: newV7(), RouteID: routeA, Name: "101"}}

		Expect(svc.LiveDataAvailable(ctx, routeA)).To(Succeed())

		want := []any{
			dtos.NewRouteVehiclesV1(routeA, repo.vehicles).WebsocketMessage(),
			dtos.NewRouteDeparturesV1(routeA, repo.departures).WebsocketMessage(),
		}
		Expect(first.received).To(Equal(want))
		Expect(second.received).To(Equal(want))
	})
})
