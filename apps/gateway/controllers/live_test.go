package controllers_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/gussettest"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
	"github.com/MaroonRides/api/internal/db/model"
)

const selectRoute = "selectRoute"

// liveRepo has the routes in names. A write waits for release, if it is set. The refresh at startup has no routes, so it does not count.
type liveRepo struct {
	names   map[uuid.UUID]string
	fresh   bool
	release chan struct{}
	err     error

	reads  atomic.Int32
	mu     sync.Mutex
	writes [][]uuid.UUID
}

func (r *liveRepo) RefreshLiveDataSubscriptions(_ context.Context, _ uuid.UUID, routeIDs []uuid.UUID) error {
	if len(routeIDs) == 0 {
		return nil
	}
	r.mu.Lock()
	r.writes = append(r.writes, routeIDs)
	r.mu.Unlock()
	if r.release != nil {
		<-r.release
	}
	return r.err
}

func (r *liveRepo) stored() [][]uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writes
}

func (r *liveRepo) IsLiveDataAvailable(context.Context, uuid.UUID) (bool, error) { return r.fresh, nil }

func (r *liveRepo) GetRouteShortName(_ context.Context, routeID uuid.UUID) (string, error) {
	name, ok := r.names[routeID]
	if !ok {
		return "", apperr.NotFound("there is no route %s", routeID)
	}
	return name, nil
}

func (r *liveRepo) GetRouteVehicles(_ context.Context, routeID uuid.UUID) ([]model.Vehicle, error) {
	r.reads.Add(1)
	return []model.Vehicle{{RouteID: routeID, Name: "101"}}, nil
}

func (r *liveRepo) GetRouteDepartures(context.Context, uuid.UUID) ([]model.Departure, error) {
	r.reads.Add(1)
	return nil, nil
}

var _ = Describe("LiveController", Label("unit"), func() {
	var (
		repo           *liveRepo
		registry       *prometheus.Registry
		routeA, routeB uuid.UUID
	)

	BeforeEach(func() {
		routeA, routeB = uuid.New(), uuid.New()
		repo = &liveRepo{names: map[uuid.UUID]string{routeA: "01", routeB: "12"}}
		registry = prometheus.NewRegistry()
	})

	startLive := func() *gussettest.App {
		return start(
			func() services.LiveDataRepository { return repo },
			func() *metrics.WebsocketMetrics { return metrics.NewWebsocketMetrics(registry) },
			services.NewLiveDataService, controllers.NewLiveController,
		)
	}
	choose := func(live *gussettest.Live, routeID uuid.UUID) {
		live.Emit[gusset.None](selectRoute, dtos.SelectRoute{RouteID: &routeID})
	}
	leave := func(live *gussettest.Live) { live.Emit[gusset.None](selectRoute, dtos.SelectRoute{}) }
	vehicles := func(live *gussettest.Live) []dtos.RouteVehiclesV1 {
		return live.Events[dtos.RouteVehiclesV1]("RouteVehiclesV1")
	}

	It("sends fresh data to the client that selects a route", func() {
		repo.fresh = true
		app := startLive()
		live, other := app.Visitor().Live("/live"), app.Visitor().Live("/live")

		choose(live, routeA)

		Expect(vehicles(live)).To(HaveLen(1))
		Expect(vehicles(live)[0].Vehicles[0].Name).To(Equal("101"))
		Expect(live.Events[dtos.RouteDeparturesV1]("RouteDeparturesV1")).To(Equal([]dtos.RouteDeparturesV1{{RouteID: routeA, Departures: []dtos.LiveDeparture{}}}))
		Expect(vehicles(other)).To(BeEmpty())
	})

	It("sends changes only for the selected route", func() {
		app := startLive()
		svc := app.Get[*services.LiveDataService]()
		live := app.Visitor().Live("/live")
		choose(live, routeA)
		choose(live, routeB)

		Expect(svc.VehiclesChanged(GinkgoT().Context(), routeA)).To(Succeed())
		Expect(svc.VehiclesChanged(GinkgoT().Context(), routeB)).To(Succeed())
		leave(live)
		Expect(svc.VehiclesChanged(GinkgoT().Context(), routeB)).To(Succeed())

		Expect(vehicles(live)).To(HaveLen(1))
		Expect(vehicles(live)[0].RouteID).To(Equal(routeB))
	})

	It("sends live data to each client of a route when it becomes available", func() {
		app := startLive()
		first, second := app.Visitor().Live("/live"), app.Visitor().Live("/live")
		choose(first, routeA)
		choose(second, routeA)
		Expect(vehicles(first)).To(BeEmpty())

		Expect(app.Get[*services.LiveDataService]().LiveDataAvailable(GinkgoT().Context(), routeA)).To(Succeed())

		for _, live := range []*gussettest.Live{first, second} {
			Expect(vehicles(live)).To(HaveLen(1))
			Expect(live.Events[dtos.RouteDeparturesV1]("RouteDeparturesV1")).To(HaveLen(1))
		}
	})

	It("reads no live data for a route without clients", func() {
		Expect(startLive().Get[*services.LiveDataService]().LiveDataAvailable(GinkgoT().Context(), routeA)).To(Succeed())

		Expect(repo.reads.Load()).To(BeZero())
	})

	It("refuses an unknown route before it stores a subscription", func() {
		live := startLive().Visitor().Live("/live")

		live.Fails("not_found", selectRoute, dtos.SelectRoute{RouteID: new(uuid.New())})

		Expect(repo.stored()).To(BeEmpty())
	})

	It("stores the subscription for each of two clients that join together, before it answers them", func() {
		repo.release = make(chan struct{})
		app := startLive()
		answered := make(chan struct{}, 2)
		for range 2 {
			live := app.Visitor().Live("/live")
			go func() {
				defer GinkgoRecover()
				choose(live, routeA)
				answered <- struct{}{}
			}()
		}

		Eventually(func() int { return app.Get[*gusset.LiveRooms]().Connections(routeA.String()) }).Should(Equal(2))
		Eventually(repo.stored).Should(HaveLen(2))
		Consistently(answered, "100ms").ShouldNot(Receive())
		close(repo.release)
		Eventually(answered).Should(Receive())
		Eventually(answered).Should(Receive())
		Expect(repo.stored()).To(Equal([][]uuid.UUID{{routeA}, {routeA}}))
	})

	It("keeps a client on its route when the subscription for the next one cannot be stored", func() {
		app := startLive()
		live := app.Visitor().Live("/live")
		choose(live, routeA)
		repo.err = errors.New("no database")

		live.Fails("internal", selectRoute, dtos.SelectRoute{RouteID: &routeB})

		rooms := app.Get[*gusset.LiveRooms]()
		Expect(rooms.Connections(routeA.String())).To(Equal(1))
		Expect(rooms.Connections(routeB.String())).To(BeZero())
	})

	It("counts the subscriptions of a route, and its clients until the last one leaves", func() {
		app := startLive()
		first, second := app.Visitor().Live("/live"), app.Visitor().Live("/live")
		choose(first, routeA)
		choose(second, routeA)
		choose(second, routeB)
		first.Close()

		Expect(testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gateway_websocket_route_clients Websocket clients subscribed, by route.
# TYPE gateway_websocket_route_clients gauge
gateway_websocket_route_clients{route="12"} 1
# HELP gateway_websocket_route_subscriptions_total Websocket subscriptions made, by route.
# TYPE gateway_websocket_route_subscriptions_total counter
gateway_websocket_route_subscriptions_total{route="01"} 2
gateway_websocket_route_subscriptions_total{route="12"} 1
`), "gateway_websocket_route_clients", "gateway_websocket_route_subscriptions_total")).To(Succeed())
	})
})
