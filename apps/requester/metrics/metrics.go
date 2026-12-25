package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	namespace = "requester"

	labelUpstream = "upstream"
	labelPath     = "path"
	labelStatus   = "status"

	// Stands in for the status code when no response came back.
	statusTransportError = "error"
)

// Upstream calls run from tens of milliseconds to about a minute.
var durationBuckets = prometheus.ExponentialBuckets(0.05, 2, 12)

type UpstreamMetrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func NewUpstreamMetrics(registry prometheus.Registerer) *UpstreamMetrics {
	m := &UpstreamMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "upstream_requests_total",
			Help:      "Requests to upstream APIs, by upstream, path and status.",
		}, []string{labelUpstream, labelPath, labelStatus}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Name:      "upstream_request_duration_seconds",
			Help:      "Time until an upstream API responded, by upstream and path.",
			Buckets:   durationBuckets,
		}, []string{labelUpstream, labelPath}),
	}
	registry.MustRegister(m.requests, m.duration)
	return m
}

func (m *UpstreamMetrics) Transport(upstream string) func(http.RoundTripper) http.RoundTripper {
	return func(next http.RoundTripper) http.RoundTripper {
		return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			start := time.Now()
			res, err := next.RoundTrip(req)
			m.duration.WithLabelValues(upstream, req.URL.Path).Observe(time.Since(start).Seconds())

			status := statusTransportError
			if err == nil {
				status = strconv.Itoa(res.StatusCode)
			}
			m.requests.WithLabelValues(upstream, req.URL.Path, status).Inc()
			return res, err
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
