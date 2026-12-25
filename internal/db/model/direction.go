package model

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

type Direction struct {
	sync.Syncable

	ID       uuid.UUID `ant:"default=uuidv7()"`
	RouteID  uuid.UUID `ant:"column=routeId"`
	SourceID string    `ant:"column=sourceId,unique" sync:"nosync"`

	Destination string
	Sequence    int
	Path        string // Google Polyline encoded

	Route *Route
}

var Directions = ant.Fields[Direction]()

func (Direction) Configure(b *ant.ModelBuilder[Direction]) {
	b.Table("direction")
	b.Index(&Directions.RouteID).And(&Directions.Destination).Unique().Name("direction_route_destination_uq")
	b.BelongsTo(&Directions.Route).OnDelete(ant.Cascade).NoIndex()
}

type DirectionAudit struct {
	sync.Tombstone

	DirectionID uuid.UUID `ant:"column=directionId"`
}

var DirectionAudits = ant.Fields[DirectionAudit]()

func (DirectionAudit) Configure(b *ant.ModelBuilder[DirectionAudit]) { b.Table("direction_audit") }
