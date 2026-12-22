package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"github.com/uptrace/bun"

	requester "github.com/MaroonRides/api/apps/requester/repositories"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("RouteDataRepository.SyncStops", Label("medium", "repository"), func() {
	var (
		bundb  *bun.DB
		repo   *requester.RouteDataRepository
		synced test.Network
		other  test.Network
		ctx    = context.Background()
	)

	BeforeEach(func() {
		bundb = test.Configure()
		repo = requester.NewRouteDataRepository(bundb)
		synced = test.CreateNetwork(bundb, "a")
		other = test.CreateNetwork(bundb, "b")
	})

	storedStopIDs := func() []uuid.UUID {
		var ids []uuid.UUID
		err := bundb.NewSelect().Model((*model.Stop)(nil)).Column("id").Scan(ctx, &ids)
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

// rowVersion changes on every write to a row, even one that stores the same values.
func rowVersion(bundb *bun.DB, row any, id uuid.UUID) string {
	var version string
	err := bundb.NewSelect().Model(row).ColumnExpr("xmin::text").Where("id = ?", id).Scan(context.Background(), &version)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return version
}

var _ = Describe("RouteDataRepository.UpdateStopAmenities", Label("medium", "repository"), func() {
	It("writes only the stops whose amenities changed", func() {
		ctx := context.Background()
		bundb := test.Configure()
		repo := requester.NewRouteDataRepository(bundb)
		changed := test.CreateNetwork(bundb, "a").Stop
		same := test.CreateNetwork(bundb, "b").Stop
		before := rowVersion(bundb, (*model.Stop)(nil), same.ID)

		Expect(repo.UpdateStopAmenities(ctx, map[string][]string{
			changed.SourceID: {"BICYCLE_RACK"},
			same.SourceID:    same.Amenities,
		})).To(Succeed())

		var stored model.Stop
		Expect(bundb.NewSelect().Model(&stored).Where("id = ?", changed.ID).Scan(ctx)).To(Succeed())
		Expect(stored.Amenities).To(Equal([]string{"BICYCLE_RACK"}))
		Expect(rowVersion(bundb, (*model.Stop)(nil), same.ID)).To(Equal(before))
	})
})

var _ = Describe("RouteDataRepository.SyncDepartures", Label("medium", "repository"), func() {
	It("writes only new and changed departures and deletes missing ones", func() {
		ctx := context.Background()
		bundb := test.Configure()
		repo := requester.NewRouteDataRepository(bundb)
		network := test.CreateNetwork(bundb, "a")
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
			var rows []model.Departure
			ExpectWithOffset(1, bundb.NewSelect().Model(&rows).Scan(ctx)).To(Succeed())
			return lo.KeyBy(rows, func(d model.Departure) int64 { return int64(d.ScheduledAt.Sub(start).Minutes()) })
		}
		stops, late := []uuid.UUID{network.Stop.ID}, start.Add(time.Hour)

		Expect(repo.SyncDepartures(ctx, stops, []model.Departure{departure(0, start), departure(1, start), departure(2, start)})).To(Succeed())
		same := stored()[0]
		before := rowVersion(bundb, (*model.Departure)(nil), same.ID)

		Expect(repo.SyncDepartures(ctx, stops, []model.Departure{departure(0, start), departure(1, late), departure(3, start)})).To(Succeed())

		after := stored()
		Expect(lo.Keys(after)).To(ConsistOf(int64(0), int64(1), int64(3)))
		Expect(after[1].EstimatedAt.Equal(late)).To(BeTrue())
		Expect(after[0].ID).To(Equal(same.ID))
		Expect(rowVersion(bundb, (*model.Departure)(nil), same.ID)).To(Equal(before))
	})
})

var _ = Describe("RouteDataRepository.SyncVehicles", Label("medium", "repository"), func() {
	It("moves seenAt forward for a vehicle that did not move", func() {
		ctx := context.Background()
		bundb := test.Configure()
		repo := requester.NewRouteDataRepository(bundb)
		network := test.CreateNetwork(bundb, "a")
		vehicle := model.Vehicle{SourceID: "bus", Name: "101", RouteID: network.Route.ID, DirectionID: network.Direction.ID}
		seenAt := func() (at time.Time) {
			ExpectWithOffset(1, bundb.NewSelect().Model((*model.Vehicle)(nil)).Column("seenAt").Scan(ctx, &at)).To(Succeed())
			return at
		}

		Expect(repo.SyncVehicles(ctx, []uuid.UUID{network.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())
		first := seenAt()
		Expect(repo.SyncVehicles(ctx, []uuid.UUID{network.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())

		Expect(seenAt()).To(BeTemporally(">", first))
	})

	It("keeps a vehicle that another sync moves to a different route at the same time", func() {
		ctx := context.Background()
		bundb := test.Configure()
		repo := requester.NewRouteDataRepository(bundb)
		from, to := test.CreateNetwork(bundb, "a"), test.CreateNetwork(bundb, "b")
		vehicle := model.Vehicle{SourceID: "bus", Name: "101", RouteID: from.Route.ID, DirectionID: from.Direction.ID}
		Expect(repo.SyncVehicles(ctx, []uuid.UUID{from.Route.ID}, []model.Vehicle{vehicle})).To(Succeed())

		move, err := bundb.BeginTx(ctx, nil)
		Expect(err).NotTo(HaveOccurred())
		_, err = move.Exec(`UPDATE "vehicle" SET "routeId" = ?`, to.Route.ID)
		Expect(err).NotTo(HaveOccurred())

		synced := make(chan error, 1)
		go func() { synced <- repo.SyncVehicles(ctx, []uuid.UUID{from.Route.ID}, nil) }()
		Eventually(func() (int, error) {
			var waiting int
			err := bundb.NewRaw(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(ctx, &waiting)
			return waiting, err
		}).Should(Equal(1))
		Expect(move.Commit()).To(Succeed())

		Expect(<-synced).To(Succeed())
		Expect(bundb.NewSelect().Model((*model.Vehicle)(nil)).Where(`"routeId" = ?`, to.Route.ID).Count(ctx)).To(Equal(1))
	})
})

var _ = Describe("RouteDataRepository.SyncDirections", Label("medium", "repository"), func() {
	var (
		bundb  *bun.DB
		repo   *requester.RouteDataRepository
		synced test.Network
		other  test.Network
		ctx    = context.Background()
	)

	BeforeEach(func() {
		bundb = test.Configure()
		repo = requester.NewRouteDataRepository(bundb)
		synced = test.CreateNetwork(bundb, "a")
		other = test.CreateNetwork(bundb, "b")
	})

	storedDirectionIDs := func() []uuid.UUID {
		var ids []uuid.UUID
		err := bundb.NewSelect().Model((*model.Direction)(nil)).Column("id").Scan(ctx, &ids)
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
		bundb *bun.DB
		repo  *requester.RouteDataRepository
		ctx   = context.Background()
	)

	BeforeEach(func() {
		bundb = test.Configure()
		repo = requester.NewRouteDataRepository(bundb)
	})

	storedIsLoop := func(shortName string) bool {
		var isLoop bool
		err := bundb.NewSelect().Model((*model.Route)(nil)).Column("isLoop").Where(`"shortName" = ?`, shortName).Scan(ctx, &isLoop)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return isLoop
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
