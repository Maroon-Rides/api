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

const appSessionsMetric = "gateway_app_sessions_total"

var _ = Describe("VersionController", Label("unit"), func() {
	var (
		app      *gussettest.App
		registry *prometheus.Registry
	)

	BeforeEach(func() {
		app = start(metrics.NewSessionMetrics, services.NewSessionService, controllers.NewVersionController)
		registry = app.Get[*prometheus.Registry]()
	})

	checkVersionWithHeaders := func(platform, version, userAgent string) {
		req := httptest.NewRequest(http.MethodGet, "/api/version/supported", nil)
		req.Header.Set("X-App-Platform", platform)
		req.Header.Set("X-App-Version", version)
		req.Header.Set("User-Agent", userAgent)
		res := app.Visitor().Send(req)
		ExpectWithOffset(1, res.Code).To(Equal(http.StatusOK))
	}

	checkVersion := func(userAgent string) {
		checkVersionWithHeaders("", "", userAgent)
	}

	It("tells apps before 3.2.0 to update", func() {
		res := app.Visitor().Send(httptest.NewRequest(http.MethodGet, "/api/version/supported", nil))

		Expect(res.Body.String()).To(MatchJSON(`{"version":"3.2.0"}`))
	})

	It("counts a session from the platform and version headers, ahead of the user agent", func() {
		checkVersionWithHeaders("web", "3.0.2", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
		checkVersionWithHeaders("android", "3.1.0", "Maroon Rides App (iOS) v3.0.0")

		Expect(testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gateway_app_sessions_total App launches, counted by the version check each launch makes, by platform and app version.
# TYPE gateway_app_sessions_total counter
gateway_app_sessions_total{platform="android",version="3.1.0"} 1
gateway_app_sessions_total{platform="web",version="3.0.2"} 1
`), appSessionsMetric)).To(Succeed())
	})

	DescribeTable("falls back to the user agent when a header is missing or malformed",
		func(platform, version string) {
			checkVersionWithHeaders(platform, version, "Maroon Rides App (Android) v3.0.1")

			Expect(testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gateway_app_sessions_total App launches, counted by the version check each launch makes, by platform and app version.
# TYPE gateway_app_sessions_total counter
gateway_app_sessions_total{platform="android",version="3.0.1"} 1
`), appSessionsMetric)).To(Succeed())
		},
		Entry("no version", "web", ""),
		Entry("unknown platform", "electron", "3.0.2"),
		Entry("version with a v prefix", "web", "v3.0.2"),
	)

	It("counts a session by platform and app version", func() {
		checkVersion("Maroon Rides App (iOS) v3.0.0")
		checkVersion("Maroon Rides App (iOS) v3.0.0")
		checkVersion("Maroon Rides App (Android) v3.0.1")

		Expect(testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gateway_app_sessions_total App launches, counted by the version check each launch makes, by platform and app version.
# TYPE gateway_app_sessions_total counter
gateway_app_sessions_total{platform="android",version="3.0.1"} 1
gateway_app_sessions_total{platform="ios",version="3.0.0"} 2
`), appSessionsMetric)).To(Succeed())
	})

	It("leaves out callers that are not the app", func() {
		checkVersion("kube-probe/1.34")
		checkVersion("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")

		Expect(testutil.CollectAndCount(registry, appSessionsMetric)).To(BeZero())
	})

	It("folds versions past the cap into one label", func() {
		for patch := range 60 {
			checkVersion(fmt.Sprintf("Maroon Rides App (iOS) v3.0.%d", patch))
		}

		Expect(testutil.CollectAndCount(registry, appSessionsMetric)).To(Equal(51))
		checkVersion("Maroon Rides App (iOS) v3.0.0")
		Expect(testutil.CollectAndCount(registry, appSessionsMetric)).To(Equal(51))
	})
})
