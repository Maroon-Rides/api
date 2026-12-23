package notify

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/uptrace/bun"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/notify"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("live data available triggers", Label("medium", "notify"), func() {
	var (
		bundb *bun.DB
		net   test.Network
		ctx   = context.Background()
	)

	BeforeEach(func() {
		bundb = test.Configure()
		net = test.CreateNetwork(bundb, "a")
	})

	markSynced := func() {
		test.Exec(bundb, `UPDATE "route" SET "departuresSyncedAt" = NOW() WHERE "id" = ?`, net.Route.ID)
	}

	It("notifies on a route's first sync", func() {
		l := listen(bundb, notify.LiveDataAvailableChannel)

		markSynced()

		Expect(l.payloads()).To(Equal([]string{net.Route.ID.String()}))
	})

	It("notifies when stale departures become fresh", func() {
		test.AgeDepartures(bundb, net.Route.ID, model.DeparturesFreshFor)
		l := listen(bundb, notify.LiveDataAvailableChannel)

		markSynced()

		Expect(l.payloads()).To(Equal([]string{net.Route.ID.String()}))
	})

	It("stays quiet when the departures were still fresh", func() {
		markSynced()
		l := listen(bundb, notify.LiveDataAvailableChannel)

		markSynced()
		test.Exec(bundb, `UPDATE "route" SET "longName" = 'Renamed' WHERE "id" = ?`, net.Route.ID)

		Expect(l.payloads()).To(BeEmpty())
	})

	It("leaves the route's sync version alone", func() {
		updateID := net.Route.UpdateID

		markSynced()

		var route model.Route
		Expect(bundb.NewSelect().Model(&route).Where(`"id" = ?`, net.Route.ID).Scan(ctx)).To(Succeed())
		Expect(route.UpdateID).To(Equal(updateID))
	})
})
