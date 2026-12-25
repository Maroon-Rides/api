package services

import (
	"fmt"
	"time"

	_ "time/tzdata"
)

// ServiceTimeZone is where the buses run. The distroless image ships no zoneinfo,
// hence the embedded tzdata.
const ServiceTimeZone = "America/Chicago"

func NewServiceLocation() (*time.Location, error) {
	location, err := time.LoadLocation(ServiceTimeZone)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", ServiceTimeZone, err)
	}
	return location, nil
}
