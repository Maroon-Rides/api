package repositories

import (
	"github.com/MaroonRides/api/apps/requester/metrics"
	"github.com/MaroonRides/api/apps/requester/repositories/gtfs"
	"github.com/MaroonRides/api/internal/busapi"
)

const (
	upstreamBusAPI = "busapi"
	upstreamGTFS   = "gtfs"
)

func NewBusAPIClient(m *metrics.UpstreamMetrics) *busapi.Client {
	return busapi.NewClient(busapi.ClientConfig{WrapTransport: m.Transport(upstreamBusAPI)})
}

func NewGTFSClient(m *metrics.UpstreamMetrics) *gtfs.Client {
	return gtfs.NewClient(gtfs.ClientConfig{WrapTransport: m.Transport(upstreamGTFS)})
}
