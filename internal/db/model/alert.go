package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

type Alert struct {
	sync.Syncable

	ID       uuid.UUID `ant:"default=uuidv7()"`
	SourceID string    `ant:"column=sourceId,unique" sync:"nosync"`

	Title       string
	Description string

	TimeRangeText  string `ant:"column=timeRangeText"`
	DailyStartTime string `ant:"column=dailyStartTime"`
	DailyEndTime   string `ant:"column=dailyEndTime"`

	StartsAt time.Time  `ant:"column=startsAt"`
	EndsAt   *time.Time `ant:"column=endsAt"`
}

var Alerts = ant.Fields[Alert]()

func (Alert) Configure(b *ant.ModelBuilder[Alert]) { b.Table("alert") }

type AlertAudit struct {
	sync.Tombstone

	AlertID uuid.UUID `ant:"column=alertId"`
}

var AlertAudits = ant.Fields[AlertAudit]()

func (AlertAudit) Configure(b *ant.ModelBuilder[AlertAudit]) { b.Table("alert_audit") }
