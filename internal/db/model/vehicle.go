package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

type Vehicle struct {
	ID       uuid.UUID `ant:"default=uuidv7()"`
	SourceID string    `ant:"column=sourceId,unique"`

	RouteID     uuid.UUID `ant:"column=routeId"`
	DirectionID uuid.UUID `ant:"column=directionId"`

	Name    string
	Lat     float64
	Lon     float64
	Heading float64
	Speed   float64

	Passengers int
	Capacity   int

	Amenities List[string]
	SeenAt    time.Time `ant:"column=seenAt,default=clock_timestamp()"`

	Route     *Route
	Direction *Direction
}

var Vehicles = ant.Fields[Vehicle]()

func (Vehicle) Configure(b *ant.ModelBuilder[Vehicle]) {
	b.Table("vehicle")
	b.Column(&Vehicles.Amenities).NotNull()
	b.BelongsTo(&Vehicles.Route).OnDelete(ant.Cascade).NoIndex()
	b.BelongsTo(&Vehicles.Direction).OnDelete(ant.Cascade).NoIndex()
}
