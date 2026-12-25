package model

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

// AlertDirection attaches an alert to a direction, which is the level upstream
// reports it at. The app shows alerts per route and rolls these up itself.
type AlertDirection struct {
	sync.Syncable

	ID          uuid.UUID `ant:"default=uuidv7()"`
	AlertID     uuid.UUID `ant:"column=alertId"`
	DirectionID uuid.UUID `ant:"column=directionId"`

	Alert     *Alert
	Direction *Direction
}

var AlertDirections = ant.Fields[AlertDirection]()

func (AlertDirection) Configure(b *ant.ModelBuilder[AlertDirection]) {
	b.Table("alert_direction")
	b.Index(&AlertDirections.AlertID).And(&AlertDirections.DirectionID).Unique().Name("alert_direction_uq")
	b.BelongsTo(&AlertDirections.Alert).OnDelete(ant.Cascade).NoIndex()
	b.BelongsTo(&AlertDirections.Direction).OnDelete(ant.Cascade).NoIndex()
}

type AlertDirectionAudit struct {
	sync.Tombstone

	AlertDirectionID uuid.UUID `ant:"column=alertDirectionId"`
}

var AlertDirectionAudits = ant.Fields[AlertDirectionAudit]()

func (AlertDirectionAudit) Configure(b *ant.ModelBuilder[AlertDirectionAudit]) {
	b.Table("alert_direction_audit")
}
