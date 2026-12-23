package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/MaroonRides/api/internal/db/sync"
)

// DeparturesFreshFor is how old stored departures can be before a new subscriber needs a new fetch.
const DeparturesFreshFor = 45 * time.Second

type Route struct {
	bun.BaseModel `bun:"table:route"`
	sync.Syncable

	ID       uuid.UUID `bun:"id,type:uuid,pk,default:uuidv7()"`
	SourceID string    `bun:"sourceId,notnull,unique" sync:"nosync"`

	ShortName     string     `bun:"shortName,notnull,unique"`
	LongName      string     `bun:"longName,notnull"`
	LightColor    string     `bun:"lightColor,notnull"`
	DarkColor     string     `bun:"darkColor,notnull"`
	IsLoop        bool       `bun:"isLoop,notnull"`
	Active        bool       `bun:"active,notnull,default:true"`
	DeactivatedAt *time.Time `bun:"deactivatedAt" sync:"nosync"`

	DeparturesSyncedAt *time.Time `bun:"departuresSyncedAt" sync:"nosync"`
}

func (r Route) HasFreshDepartures() bool {
	return r.DeparturesSyncedAt != nil && time.Since(*r.DeparturesSyncedAt) < DeparturesFreshFor
}

type RouteAudit struct {
	bun.BaseModel `bun:"table:route_audit"`
	sync.Tombstone

	RouteID uuid.UUID `bun:"routeId,type:uuid,notnull"`
}
