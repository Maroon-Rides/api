package notify

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/notify"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("live data available triggers", Label("medium", "notify"), func() {
	var (
		database *model.DB
		net      test.Network
		ctx      = context.Background()
	)

	BeforeEach(func() {
		database = test.Configure()
		net = test.CreateNetwork(database, "a")
	})

	markSynced := func() {
		test.Exec(database, `UPDATE "route" SET "departuresSyncedAt" = NOW() WHERE "id" = ?`, net.Route.ID)
	}

	It("notifies on a route's first sync", func() {
		l := listen(database, notify.LiveDataAvailableChannel)

		markSynced()

		Expect(l.payloads()).To(Equal([]string{net.Route.ID.String()}))
	})

	It("notifies when stale departures become fresh", func() {
		test.AgeDepartures(database, net.Route.ID, model.DeparturesFreshFor)
		l := listen(database, notify.LiveDataAvailableChannel)

		markSynced()

		Expect(l.payloads()).To(Equal([]string{net.Route.ID.String()}))
	})

	It("stays quiet when the departures were still fresh", func() {
		markSynced()
		l := listen(database, notify.LiveDataAvailableChannel)

		markSynced()
		test.Exec(database, `UPDATE "route" SET "longName" = 'Renamed' WHERE "id" = ?`, net.Route.ID)

		Expect(l.payloads()).To(BeEmpty())
	})

	It("leaves the route's sync version alone", func() {
		updateID := net.Route.UpdateID

		markSynced()

		route, err := database.Routes.Find(ctx, net.Route.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(route.UpdateID).To(Equal(updateID))
	})
})
