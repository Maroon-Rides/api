package notify

import (
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/repositories"
	"github.com/MaroonRides/api/internal/db/notify"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("live data subscription triggers", Label("medium", "notify"), func() {
	It("notifies only for the first of many subscriptions to a route", func() {
		database := test.Configure()
		repo := repositories.NewLiveDataRepository(database)
		routeID := test.CreateNetwork(database, "a").Route.ID
		gateway, otherGateway := uuid.New(), uuid.New()
		l := listen(database, notify.LiveDataSubscriptionsChannel)

		for _, clientID := range []uuid.UUID{gateway, gateway, otherGateway, gateway} {
			Expect(repo.RefreshLiveDataSubscriptions(context.Background(), clientID, []uuid.UUID{routeID})).To(Succeed())
		}

		Expect(l.payloads()).To(Equal([]string{routeID.String()}))
	})
})
