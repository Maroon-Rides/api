package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/apps/requester/repositories"
	requester "github.com/MaroonRides/api/apps/requester/services"
	"github.com/MaroonRides/api/internal/busapi"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

const (
	nextDepartTimesPath = "/RouteMap/GetNextDepartTimes"
	vehiclesPath        = "/RouteMap/GetVehicles"
)

var routeDirectionKeyField = regexp.MustCompile(`^routeDirectionKeys\[(\d+)\]\[(routeKey|directionKey)\]$`)

// fakeBusAPI records the route directions asked for at each stop.
type fakeBusAPI struct {
	mu          sync.Mutex
	requests    map[string][][]busapi.RouteDirectionPair
	failingStop string
}

func newFakeBusAPI() (*fakeBusAPI, *busapi.Client) {
	fake := &fakeBusAPI{requests: map[string][][]busapi.RouteDirectionPair{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	DeferCleanup(server.Close)

	client := busapi.NewClient(busapi.ClientConfig{
		Auth:       busapi.StaticAuth{},
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	})
	return fake, client
}

func (f *fakeBusAPI) serve(w http.ResponseWriter, r *http.Request) {
	defer GinkgoRecover()
	if r.URL.Path == vehiclesPath {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `[]`)
		return
	}
	Expect(r.URL.Path).To(Equal(nextDepartTimesPath))

	body, err := io.ReadAll(r.Body)
	Expect(err).NotTo(HaveOccurred())
	form, err := url.ParseQuery(string(body))
	Expect(err).NotTo(HaveOccurred())

	f.mu.Lock()
	f.requests[form.Get("stopCode")] = append(f.requests[form.Get("stopCode")], routeDirectionPairs(form))
	f.mu.Unlock()

	if f.failingStop != "" && form.Get("stopCode") == f.failingStop {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"amenities":[],"routeDirectionTimes":[]}`)
}

func routeDirectionPairs(form url.Values) []busapi.RouteDirectionPair {
	byIndex := map[string]*busapi.RouteDirectionPair{}
	for field, values := range form {
		match := routeDirectionKeyField.FindStringSubmatch(field)
		if match == nil {
			continue
		}
		pair, ok := byIndex[match[1]]
		if !ok {
			pair = &busapi.RouteDirectionPair{}
			byIndex[match[1]] = pair
		}
		if match[2] == "routeKey" {
			pair.RouteKey = values[0]
		} else {
			pair.DirectionKey = values[0]
		}
	}

	var pairs []busapi.RouteDirectionPair
	for _, pair := range byIndex {
		pairs = append(pairs, *pair)
	}
	return pairs
}

func pairOf(n test.Network) busapi.RouteDirectionPair {
	return busapi.RouteDirectionPair{RouteKey: n.Route.SourceID, DirectionKey: n.Direction.SourceID}
}

func subscribe(database *model.DB, routeID uuid.UUID) {
	test.Insert(database, &model.LiveDataSubscription{RouteID: routeID, ClientID: uuid.New()})
}

var _ = Describe("LiveDataService departures", func() {
	var (
		ctx      = context.Background()
		database *model.DB
		fake     *fakeBusAPI
		svc      *requester.LiveDataService
		a, b     test.Network
		sharedID string
	)

	BeforeEach(func() {
		database = test.Configure()

		var client *busapi.Client
		fake, client = newFakeBusAPI()
		svc = requester.NewLiveDataService(client, repositories.NewRouteDataRepository(database))

		a = test.CreateNetwork(database, "a")
		b = test.CreateNetwork(database, "b")
		test.Insert(database, &model.Stop{DirectionID: b.Direction.ID, SourceID: a.Stop.SourceID, Name: a.Stop.Name, Amenities: []string{}, Sequence: 2})
		sharedID = a.Stop.SourceID
	})

	It("asks for every subscribed route at a shared stop in one call", func() {
		subscribe(database, a.Route.ID)
		subscribe(database, b.Route.ID)

		Expect(svc.SyncSubscribedDepartures(ctx)).To(Succeed())

		Expect(fake.requests).To(HaveLen(2))
		Expect(fake.requests[sharedID]).To(HaveLen(1))
		Expect(fake.requests[sharedID][0]).To(ConsistOf(pairOf(a), pairOf(b)))
		Expect(fake.requests[b.Stop.SourceID]).To(ConsistOf(ConsistOf(pairOf(b))))
	})

	It("marks a route synced unless its every request failed", func() {
		subscribe(database, a.Route.ID)
		subscribe(database, b.Route.ID)
		fake.failingStop = sharedID

		Expect(svc.SyncSubscribedDepartures(ctx)).To(Succeed())

		Expect(hasFreshDepartures(database, a.Route.ID)).To(BeFalse())
		Expect(hasFreshDepartures(database, b.Route.ID)).To(BeTrue())
	})

	It("fetches for a new subscription only when the departures are not fresh", func() {
		test.AgeDepartures(database, a.Route.ID, model.DeparturesFreshFor-5*time.Second)
		Expect(svc.SubscriptionAdded(ctx, a.Route.ID)).To(Succeed())
		Expect(fake.requests).To(BeEmpty())

		test.AgeDepartures(database, a.Route.ID, model.DeparturesFreshFor)
		Expect(svc.SubscriptionAdded(ctx, a.Route.ID)).To(Succeed())
		Expect(fake.requests).To(HaveKey(sharedID))
	})

	It("leaves unsubscribed routes out of a shared stop", func() {
		subscribe(database, a.Route.ID)

		Expect(svc.SyncSubscribedDepartures(ctx)).To(Succeed())

		Expect(fake.requests).To(HaveLen(1))
		Expect(fake.requests[sharedID]).To(ConsistOf(ConsistOf(pairOf(a))))
	})

	It("leaves out routes whose only subscription went stale", func() {
		subscribe(database, a.Route.ID)
		subscribe(database, b.Route.ID)
		makeStale(database, b.Route.ID)

		Expect(svc.SyncSubscribedDepartures(ctx)).To(Succeed())

		Expect(fake.requests).To(HaveLen(1))
		Expect(fake.requests[sharedID]).To(ConsistOf(ConsistOf(pairOf(a))))
	})
})

var _ = Describe("LiveDataService subscription reaper", func() {
	var (
		ctx      = context.Background()
		database *model.DB
		svc      *requester.LiveDataService
		fresh    test.Network
		stale    test.Network
	)

	BeforeEach(func() {
		database = test.Configure()
		_, client := newFakeBusAPI()
		svc = requester.NewLiveDataService(client, repositories.NewRouteDataRepository(database))

		fresh = test.CreateNetwork(database, "fresh")
		stale = test.CreateNetwork(database, "stale")
		subscribe(database, fresh.Route.ID)
		subscribe(database, stale.Route.ID)
		makeStale(database, stale.Route.ID)
	})

	It("deletes only stale subscriptions", func() {
		Expect(svc.ReapStaleSubscriptions(ctx)).To(Succeed())

		Expect(ant.Pluck(ctx, database.LiveDataSubscriptions.Query(), &model.LiveDataSubscriptions.RouteID)).To(Equal([]uuid.UUID{fresh.Route.ID}))
	})
})

func makeStale(database *model.DB, routeID uuid.UUID) {
	test.Exec(database,
		`UPDATE "live_data_subscriptions" SET "lastUpdatedAt" = NOW() - make_interval(secs => ?) WHERE "routeId" = ?`,
		(model.LiveDataSubscriptionStaleAfter + time.Second).Seconds(), routeID)
}

func hasFreshDepartures(database *model.DB, routeID uuid.UUID) bool {
	route, err := database.Routes.Find(context.Background(), routeID)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return route.HasFreshDepartures()
}
