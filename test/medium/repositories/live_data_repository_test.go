package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/uptrace/bun"

	"github.com/MaroonRides/api/apps/gateway/repositories"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("LiveDataRepository", Label("medium", "repository"), func() {
	var (
		bundb *bun.DB
		repo  *repositories.LiveDataRepository
		net   test.Network
		ctx   = context.Background()
	)

	BeforeEach(func() {
		bundb = test.Configure()
		repo = repositories.NewLiveDataRepository(bundb)
		net = test.CreateNetwork(bundb, "a")
	})

	available := func() bool {
		ok, err := repo.IsLiveDataAvailable(ctx, net.Route.ID)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return ok
	}

	It("reports a route available only while its departures are fresh", func() {
		Expect(available()).To(BeFalse())

		test.AgeDepartures(bundb, net.Route.ID, model.DeparturesFreshFor-5*time.Second)
		Expect(available()).To(BeTrue())

		test.AgeDepartures(bundb, net.Route.ID, model.DeparturesFreshFor+time.Second)
		Expect(available()).To(BeFalse())
	})

	It("keeps the subscription of a route it no longer refreshes", func() {
		gatewayID, other := uuid.New(), test.CreateNetwork(bundb, "b")
		Expect(repo.RefreshLiveDataSubscriptions(ctx, gatewayID, []uuid.UUID{net.Route.ID})).To(Succeed())
		Expect(repo.RefreshLiveDataSubscriptions(ctx, gatewayID, []uuid.UUID{other.Route.ID})).To(Succeed())

		var routeIDs []uuid.UUID
		Expect(bundb.NewSelect().Model((*model.LiveDataSubscription)(nil)).Column("routeId").Scan(ctx, &routeIDs)).To(Succeed())
		Expect(routeIDs).To(ConsistOf(net.Route.ID, other.Route.ID))
	})

	It("reads a route's short name", func() {
		Expect(repo.GetRouteShortName(ctx, net.Route.ID)).To(Equal(net.Route.ShortName))
	})

	It("fails to read the short name of an unknown route", func() {
		_, err := repo.GetRouteShortName(ctx, uuid.New())
		Expect(err).To(HaveOccurred())
	})
})
