package repositories

import "github.com/MaroonRides/api/internal/busapi"

func NewBusAPIClient() *busapi.Client {
	return busapi.NewClient(busapi.ClientConfig{})
}
