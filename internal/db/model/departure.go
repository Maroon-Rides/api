package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

type Departure struct {
	ID uuid.UUID `ant:"default=uuidv7()"`

	RouteID     uuid.UUID `ant:"column=routeId"`
	StopID      uuid.UUID `ant:"column=stopId"`
	ScheduledAt time.Time `ant:"column=scheduledAt"`

	EstimatedAt *time.Time `ant:"column=estimatedAt"`
	IsCancelled bool       `ant:"column=isCancelled"`

	Route *Route
	Stop  *Stop
}

var Departures = ant.Fields[Departure]()

func (Departure) Configure(b *ant.ModelBuilder[Departure]) {
	b.Table("departure")
	b.Index(&Departures.StopID).And(&Departures.ScheduledAt).Unique().Name("departure_slot_uq")
	b.BelongsTo(&Departures.Route).OnDelete(ant.Cascade).NoIndex()
	b.BelongsTo(&Departures.Stop).OnDelete(ant.Cascade).NoIndex()
}
