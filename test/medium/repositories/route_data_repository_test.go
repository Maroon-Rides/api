package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"

	requester "github.com/MaroonRides/api/apps/requester/repositories"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("RouteDataRepository.SyncStops", Label("medium", "repository"), func() {
	var (
		database *model.DB
		repo     *requester.RouteDataRepository
		synced   test.Network
		other    test.Network
		ctx      = context.Background()
	)

	BeforeEach(func() {
		database = test.Configure()
		repo = requester.NewRouteDataRepository(database)
		synced = test.CreateNetwork(database, "a")
		other = test.CreateNetwork(database, "b")
	})

	storedStopIDs := func() []uuid.UUID {
		ids, err := ant.Pluck(ctx, database.Stops.Query(), &model.Stops.ID)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return ids
	}

	It("keeps a stop the direction still serves", func() {
		Expect(repo.SyncStops(ctx, []uuid.UUID{synced.Direction.ID}, []model.Stop{synced.Stop})).To(Succeed())

		Expect(storedStopIDs()).To(ConsistOf(synced.Stop.ID, other.Stop.ID))
	})

	It("removes a stop the direction no longer serves, leaving other directions alone", func() {
		moved := model.Stop{DirectionID: synced.Direction.ID, SourceID: "moved", Name: "Moved"}

		Expect(repo.SyncStops(ctx, []uuid.UUID{synced.Direction.ID}, []model.Stop{moved})).To(Succeed())

		Expect(storedStopIDs()).To(HaveLen(2))
		Expect(storedStopIDs()).To(ContainElement(other.Stop.ID))
		Expect(storedStopIDs()).NotTo(ContainElement(synced.Stop.ID))
	})

	It("removes every stop of a direction that now has none", func() {
		Expect(repo.SyncStops(ctx, []uuid.UUID{synced.Direction.ID}, nil)).To(Succeed())

		Expect(storedStopIDs()).To(Equal([]uuid.UUID{other.Stop.ID}))
	})
})

var _ = Describe("RouteDataRepository.UpdateStopAmenities", Label("medium", "repository"), func() {
	It("replaces the amenities of the given stops, leaving others alone", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewRouteDataRepository(database)
		changed := test.CreateNetwork(database, "a").Stop
		cleared := test.CreateNetwork(database, "b").Stop
		other := test.CreateNetwork(database, "c").Stop

		Expect(repo.UpdateStopAmenities(ctx, map[string][]string{
			changed.SourceID: {"BICYCLE_RACK"},
			cleared.SourceID: nil,
		})).To(Succeed())

		stops, err := repo.GetStops(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(lo.SliceToMap(stops, func(s model.Stop) (uuid.UUID, []string) { return s.ID, s.Amenities })).To(Equal(map[uuid.UUID][]string{
			changed.ID: {"BICYCLE_RACK"},
			cleared.ID: {},
			other.ID:   other.Amenities,
		}))
	})
})

var _ = Describe("RouteDataRepository.SyncDepartures", Label("medium", "repository"), func() {
	It("writes new and changed departures and deletes missing ones", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewRouteDataRepository(database)
		network := test.CreateNetwork(database, "a")
		start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
		departure := func(minute int, estimatedAt time.Time) model.Departure {
			return model.Departure{
				RouteID:     network.Route.ID,
				StopID:      network.Stop.ID,
				ScheduledAt: start.Add(time.Duration(minute) * time.Minute),
				EstimatedAt: &estimatedAt,
			}
		}
		stored := func() map[int64]model.Departure {
			rows, err := database.Departures.All(ctx)
			ExpectWithOffset(1, err).NotTo(HaveOccurred())
			return lo.KeyBy(lo.FromSlicePtr(rows), func(d model.Departure) int64 { return int64(d.ScheduledAt.Sub(start).Minutes()) })
		}
		stops, late := []uuid.UUID{network.Stop.ID}, start.Add(time.Hour)

		Expect(repo.SyncDepartures(ctx, stops, []model.Departure{departure(0, start), departure(1, start), departure(2, start)})).To(Succeed())
		same := stored()[0]

		Expect(repo.SyncDepartures(ctx, stops, []model.Departure{departure(0, start), departure(1, late), departure(3, start)})).To(Succeed())

		after := stored()
		Expect(lo.Keys(after)).To(ConsistOf(int64(0), int64(1), int64(3)))
		Expect(after[1].EstimatedAt.Equal(late)).To(BeTrue())
		Expect(after[0].ID).To(Equal(same.ID))
	})
})

var _ = Describe("RouteDataRepository.SyncVehicles", Label("medium", "repository"), func() {
	It("moves seenAt forward for a vehicle that did not move", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewRouteDataRepository(database)
		network := test.CreateNetwork(database, "a")
		vehicle := model.Vehicle{SourceID: "bus", Name: "101", RouteID: network.Route.ID, DirectionID: network.Direction.ID}
		seenAt := func() time.Time {
			stored, err := database.Vehicles.Single(ctx)
			ExpectWithOffset(1, err).NotTo(HaveOccurred())
			return stored.SeenAt
		}

		Expect(repo.SyncVehicles(ctx, []uuid.UUID{network.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())
		first := seenAt()
		Expect(repo.SyncVehicles(ctx, []uuid.UUID{network.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())

		Expect(seenAt()).To(BeTemporally(">", first))
	})

	It("keeps a vehicle that another sync moves to a different route at the same time", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewRouteDataRepository(database)
		from, to := test.CreateNetwork(database, "a"), test.CreateNetwork(database, "b")
		vehicle := model.Vehicle{SourceID: "bus", Name: "101", RouteID: from.Route.ID, DirectionID: from.Direction.ID}
		Expect(repo.SyncVehicles(ctx, []uuid.UUID{from.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())

		move, err := ant.Begin(ctx, database)
		Expect(err).NotTo(HaveOccurred())
		test.Exec(move, `UPDATE "vehicle" SET "routeId" = ?`, to.Route.ID)

		synced := make(chan error, 1)
		go func() { synced <- repo.SyncVehicles(ctx, []uuid.UUID{from.Route.ID}, nil) }()
		Eventually(func() (int, error) {
			waiting, err := ant.Raw[int](database, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).First(ctx)
			return lo.FromPtr(waiting), err
		}).Should(Equal(1))
		Expect(move.Commit()).To(Succeed())

		Expect(<-synced).To(Succeed())
		Expect(database.Vehicles.Where(ant.Eq(&model.Vehicles.RouteID, to.Route.ID)).Count(ctx)).To(BeEquivalentTo(1))
	})
})

var _ = Describe("RouteDataRepository.SyncDirections", Label("medium", "repository"), func() {
	var (
		database *model.DB
		repo     *requester.RouteDataRepository
		synced   test.Network
		other    test.Network
		ctx      = context.Background()
	)

	BeforeEach(func() {
		database = test.Configure()
		repo = requester.NewRouteDataRepository(database)
		synced = test.CreateNetwork(database, "a")
		other = test.CreateNetwork(database, "b")
	})

	storedDirectionIDs := func() []uuid.UUID {
		ids, err := ant.Pluck(ctx, database.Directions.Query(), &model.Directions.ID)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return ids
	}

	It("keeps a direction the route still runs", func() {
		_, err := repo.SyncDirections(ctx, []uuid.UUID{synced.Route.ID}, []model.Direction{synced.Direction})
		Expect(err).NotTo(HaveOccurred())

		Expect(storedDirectionIDs()).To(ConsistOf(synced.Direction.ID, other.Direction.ID))
	})

	It("removes a direction the route no longer runs, leaving other routes alone", func() {
		replacement := model.Direction{RouteID: synced.Route.ID, SourceID: "replacement", Destination: "Replacement"}

		_, err := repo.SyncDirections(ctx, []uuid.UUID{synced.Route.ID}, []model.Direction{replacement})
		Expect(err).NotTo(HaveOccurred())

		Expect(storedDirectionIDs()).To(HaveLen(2))
		Expect(storedDirectionIDs()).To(ContainElement(other.Direction.ID))
		Expect(storedDirectionIDs()).NotTo(ContainElement(synced.Direction.ID))
	})
})

var _ = Describe("RouteDataRepository.UpsertRoutes", Label("medium", "repository"), func() {
	var (
		database *model.DB
		repo     *requester.RouteDataRepository
		ctx      = context.Background()
	)

	BeforeEach(func() {
		database = test.Configure()
		repo = requester.NewRouteDataRepository(database)
	})

	storedIsLoop := func(shortName string) bool {
		route, err := database.Routes.Where(ant.Eq(&model.Routes.ShortName, shortName)).Single(ctx)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return route.IsLoop
	}

	gameday := model.Route{SourceID: "gameday", ShortName: "BF", LongName: "Gameday Bonfire", LightColor: "#500000", DarkColor: "#ffffff"}

	It("stores a route that does not loop", func() {
		_, err := repo.UpsertRoutes(ctx, []model.Route{gameday})
		Expect(err).NotTo(HaveOccurred())

		Expect(storedIsLoop("BF")).To(BeFalse())
	})

	It("updates whether a stored route loops", func() {
		looping := gameday
		looping.IsLoop = true
		_, err := repo.UpsertRoutes(ctx, []model.Route{looping})
		Expect(err).NotTo(HaveOccurred())

		_, err = repo.UpsertRoutes(ctx, []model.Route{gameday})
		Expect(err).NotTo(HaveOccurred())

		Expect(storedIsLoop("BF")).To(BeFalse())
	})

	It("makes a route that returns to the feed active again", func() {
		_, err := repo.UpsertRoutes(ctx, []model.Route{gameday})
		Expect(err).NotTo(HaveOccurred())
		Expect(repo.DeactivateInactiveRoutes(ctx, []string{"other"})).To(Succeed())

		stored, err := repo.UpsertRoutes(ctx, []model.Route{gameday})
		Expect(err).NotTo(HaveOccurred())

		Expect(stored).To(HaveKey("gameday"))
		Expect(stored["gameday"].Active).To(BeTrue())
		Expect(stored["gameday"].DeactivatedAt).To(BeNil())
	})
})
