package model

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

// Stop is where one direction stops. Upstream reuses a stop code across routes
// for stops with different names and locations, so a code alone is not a stop.
type Stop struct {
	sync.Syncable

	ID          uuid.UUID `ant:"default=uuidv7()"`
	DirectionID uuid.UUID `ant:"column=directionId"`
	SourceID    string    `ant:"column=sourceId" sync:"nosync"`

	Name        string
	Lat         float64
	Lon         float64
	Amenities   List[string]
	Sequence    int
	IsTimepoint bool `ant:"column=isTimepoint,default=false"`

	Direction *Direction
}

var Stops = ant.Fields[Stop]()

func (Stop) Configure(b *ant.ModelBuilder[Stop]) {
	b.Table("stop")
	b.Column(&Stops.Amenities).NotNull()
	b.Index(&Stops.DirectionID).And(&Stops.SourceID).Unique().Name("stop_direction_source_uq")
	b.BelongsTo(&Stops.Direction).OnDelete(ant.Cascade).NoIndex()
}

type StopAudit struct {
	sync.Tombstone

	StopID uuid.UUID `ant:"column=stopId"`
}

var StopAudits = ant.Fields[StopAudit]()

func (StopAudit) Configure(b *ant.ModelBuilder[StopAudit]) { b.Table("stop_audit") }
