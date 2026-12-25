package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

// DeparturesFreshFor is how old stored departures can be before a new subscriber needs a new fetch.
const DeparturesFreshFor = 45 * time.Second

type Route struct {
	sync.Syncable

	ID       uuid.UUID `ant:"default=uuidv7()"`
	SourceID string    `ant:"column=sourceId,unique" sync:"nosync"`

	ShortName     string     `ant:"column=shortName,unique"`
	LongName      string     `ant:"column=longName"`
	LightColor    string     `ant:"column=lightColor"`
	DarkColor     string     `ant:"column=darkColor"`
	IsLoop        bool       `ant:"column=isLoop"`
	Active        bool       `ant:"default=true"`
	DeactivatedAt *time.Time `ant:"column=deactivatedAt" sync:"nosync"`

	DeparturesSyncedAt *time.Time `ant:"column=departuresSyncedAt" sync:"nosync"`
}

var Routes = ant.Fields[Route]()

func (Route) Configure(b *ant.ModelBuilder[Route]) { b.Table("route") }

func (r Route) HasFreshDepartures() bool {
	return r.DeparturesSyncedAt != nil && time.Since(*r.DeparturesSyncedAt) < DeparturesFreshFor
}

type RouteAudit struct {
	sync.Tombstone

	RouteID uuid.UUID `ant:"column=routeId"`
}

var RouteAudits = ant.Fields[RouteAudit]()

func (RouteAudit) Configure(b *ant.ModelBuilder[RouteAudit]) { b.Table("route_audit") }
