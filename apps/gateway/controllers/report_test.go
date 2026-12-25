package controllers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/bwees/gusset/gussettest"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
)

const (
	reportsPath = "/api/reports"

	syncFailuresMetric = "gateway_sync_failures_total"
	reportEventsMetric = "gateway_report_events_total"
)

var _ = Describe("ReportController", Label("unit"), func() {
	var (
		app      *gussettest.App
		registry *prometheus.Registry
	)

	BeforeEach(func() {
		app = start(metrics.NewSyncMetrics, metrics.NewReportMetrics, services.NewReportService, controllers.NewReportController)
		registry = app.Get[*prometheus.Registry]()
	})

	report := func(events ...string) *httptest.ResponseRecorder {
		return postJSON(app, reportsPath, fmt.Sprintf(`{"events":[%s]}`, strings.Join(events, ",")))
	}

	expectMetrics := func(expected string, names ...string) {
		ExpectWithOffset(1, testutil.GatherAndCompare(registry, strings.NewReader(expected), names...)).To(Succeed())
	}

	It("counts a failure from an empty database apart from one with checkpoints", func() {
		res := report(
			`{"type":"SyncFailedInvalidLineV1","payload":{"protocol":1,"acks":[],"message":"bad line"}}`,
			`{"type":"SyncFailedApplyV1","payload":{"protocol":1,"acks":["RouteV1|x"]}}`,
			`{"type":"SyncFailedHTTPStatusV1","payload":{"protocol":1,"acks":["nope"],"status":400}}`,
		)

		Expect(res.Code).To(Equal(http.StatusNoContent), res.Body.String())
		expectMetrics(`
# HELP gateway_sync_failures_total Failed syncs reported by clients, by failure code and what the sync started from.
# TYPE gateway_sync_failures_total counter
gateway_sync_failures_total{code="apply",start="checkpoint"} 1
gateway_sync_failures_total{code="apply",start="empty"} 0
gateway_sync_failures_total{code="http_status",start="checkpoint"} 1
gateway_sync_failures_total{code="http_status",start="empty"} 0
gateway_sync_failures_total{code="invalid_line",start="checkpoint"} 0
gateway_sync_failures_total{code="invalid_line",start="empty"} 1
`, syncFailuresMetric)
	})

	It("drops events it cannot read and keeps the rest", func() {
		res := report(
			`{"type":"TripPlannedV9","payload":{}}`,
			`{"type":"SyncFailedApplyV1","payload":{"protocol":9,"acks":[]}}`,
			`{"type":"SyncFailedApplyV1","payload":"nope"}`,
			fmt.Sprintf(`{"type":"SyncFailedApplyV1","payload":{"protocol":1,"acks":["%s"]}}`, strings.Repeat(`a","`, 64)+"a"),
			`{"type":"SyncFailedApplyV1","payload":{"protocol":1,"acks":[]}}`,
		)

		Expect(res.Code).To(Equal(http.StatusNoContent), res.Body.String())
		expectMetrics(`
# HELP gateway_report_events_total Client report events received, by type and outcome.
# TYPE gateway_report_events_total counter
gateway_report_events_total{outcome="dropped",type="SyncFailedApplyV1"} 3
gateway_report_events_total{outcome="dropped",type="unknown"} 1
gateway_report_events_total{outcome="recorded",type="SyncFailedApplyV1"} 1
`, reportEventsMetric)
	})

	It("accepts null, which openapi.json allowed before gusset", func() {
		Expect(postJSON(app, reportsPath, `{"events":null}`).Code).To(Equal(http.StatusNoContent))
	})

	DescribeTable("rejects bad requests",
		func(body string, status int) {
			res := postJSON(app, reportsPath, body)

			Expect(res.Code).To(Equal(status), res.Body.String())
			Expect(testutil.CollectAndCount(registry, reportEventsMetric)).To(BeZero())
		},
		Entry("too many events", fmt.Sprintf(`{"events":[%s]}`, strings.TrimSuffix(strings.Repeat(`{"type":"x","payload":{}},`, 51), ",")), http.StatusUnprocessableEntity),
		Entry("a malformed body", `{"events":`, http.StatusBadRequest),
		Entry("a body past the size limit", fmt.Sprintf(`{"events":[],"pad":"%s"}`, strings.Repeat("a", 256<<10)), http.StatusRequestEntityTooLarge),
	)
})
