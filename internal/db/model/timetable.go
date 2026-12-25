package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/internal/db/sync"
)

type Timetable struct {
	sync.Syncable

	ID          uuid.UUID `ant:"default=uuidv7()"`
	StopID      uuid.UUID `ant:"column=stopId"`
	ServiceDate time.Time `ant:"column=serviceDate"`
	Departures  []time.Time

	Stop *Stop
}

var Timetables = ant.Fields[Timetable]()

func (Timetable) Configure(b *ant.ModelBuilder[Timetable]) {
	b.Table("timetable")
	b.Column(&Timetables.ServiceDate).Type("date")
	b.Column(&Timetables.Departures).NotNull()
	b.Index(&Timetables.StopID).And(&Timetables.ServiceDate).Unique().Name("timetable_slot_uq")
	b.BelongsTo(&Timetables.Stop).OnDelete(ant.Cascade).NoIndex()
}

type TimetableAudit struct {
	sync.Tombstone

	TimetableID uuid.UUID `ant:"column=timetableId"`
}

var TimetableAudits = ant.Fields[TimetableAudit]()

func (TimetableAudit) Configure(b *ant.ModelBuilder[TimetableAudit]) { b.Table("timetable_audit") }
