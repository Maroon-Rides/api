package controllers_test

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
)

// A nil repository proves validation happens before the database is touched.
func newSyncServiceWithoutDatabase(m *metrics.SyncMetrics) *services.SyncService {
	return services.NewSyncService(nil, m)
}

var _ = Describe("SyncController", Label("unit"), func() {
	DescribeTable("rejects bad requests before streaming",
		func(body string, status int) {
			app := start(metrics.NewSyncMetrics, newSyncServiceWithoutDatabase, controllers.NewSyncController)

			res := postJSON(app, "/api/sync/stream", body)

			Expect(res.Code).To(Equal(status), res.Body.String())
			Expect(res.Header().Get("Content-Type")).NotTo(ContainSubstring(controllers.JSONLinesContentType))
		},
		Entry("an unknown protocol", `{"protocol":9,"types":["RoutesV1"],"acks":[]}`, http.StatusUnprocessableEntity),
		Entry("an unknown type", `{"protocol":1,"types":["TripsV1"]}`, http.StatusUnprocessableEntity),
		Entry("no types", `{"protocol":1,"types":[]}`, http.StatusUnprocessableEntity),
		Entry("null types", `{"protocol":1,"types":null}`, http.StatusUnprocessableEntity),
		Entry("a bad ack", `{"protocol":1,"types":["RoutesV1"],"acks":["RouteV1|nope"]}`, http.StatusUnprocessableEntity),
		Entry("a malformed body", `{"protocol":1,"types":`, http.StatusBadRequest),
	)
})
