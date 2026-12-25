package test

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/gomega"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

// Network is one route with every synced table below it filled in.
type Network struct {
	Route          model.Route
	Direction      model.Direction
	Stop           model.Stop
	Alert          model.Alert
	AlertDirection model.AlertDirection
	Timetable      model.Timetable
}

// CreateNetwork fills every synced table. The name keeps unique columns apart across calls.
func CreateNetwork(database *model.DB, name string) Network {
	n := Network{
		Route: model.Route{
			SourceID:   "route-" + name,
			ShortName:  name,
			LongName:   "Route " + name,
			LightColor: "#500000",
			DarkColor:  "#ffffff",
			IsLoop:     true,
			Active:     true,
		},
		Alert: model.Alert{
			SourceID:       "alert-" + name,
			Title:          "Detour " + name,
			Description:    "Construction",
			TimeRangeText:  "All day",
			DailyStartTime: "00:00",
			DailyEndTime:   "23:59",
			StartsAt:       time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	Insert(database, &n.Route)
	Insert(database, &n.Alert)

	n.Direction = model.Direction{
		RouteID:     n.Route.ID,
		SourceID:    "direction-" + name,
		Destination: "Downtown",
		Sequence:    1,
		Path:        "_p~iF~ps|U_ulLnnqC",
	}
	Insert(database, &n.Direction)

	n.Stop = model.Stop{
		DirectionID: n.Direction.ID,
		SourceID:    "stop-" + name,
		Name:        "Stop " + name,
		Lat:         30.6187,
		Lon:         -96.3365,
		Amenities:   []string{"shelter"},
		Sequence:    1,
		IsTimepoint: true,
	}
	Insert(database, &n.Stop)

	n.AlertDirection = model.AlertDirection{AlertID: n.Alert.ID, DirectionID: n.Direction.ID}
	n.Timetable = model.Timetable{
		StopID:      n.Stop.ID,
		ServiceDate: time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC),
		Departures: []time.Time{
			time.Date(2026, 9, 27, 14, 30, 0, 0, time.UTC),
			time.Date(2026, 9, 27, 14, 45, 0, 0, time.UTC),
		},
	}
	Insert(database, &n.AlertDirection)
	Insert(database, &n.Timetable)

	return n
}

func Insert[M any](database *model.DB, row *M) {
	ExpectWithOffset(1, sync.TableOf[M](database).Insert(context.Background(), row)).To(Succeed())
}

func Exec(database ant.Handle, query string, args ...any) {
	_, err := ant.Raw[any](database, query, args...).Exec(context.Background())
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
}

// UUIDv7Ago mints a uuidv7 on the database clock as if it were minted `ago` in the past.
func UUIDv7Ago(database *model.DB, ago time.Duration) uuid.UUID {
	id, err := ant.Raw[uuid.UUID](database, "SELECT uuidv7(-make_interval(secs => ?))", ago.Seconds()).First(context.Background())
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return *id
}

// AgeDepartures makes a route's departures look synced that long ago.
func AgeDepartures(database *model.DB, routeID uuid.UUID, age time.Duration) {
	Exec(database, `UPDATE "route" SET "departuresSyncedAt" = NOW() - make_interval(secs => ?) WHERE "id" = ?`, age.Seconds(), routeID)
}
