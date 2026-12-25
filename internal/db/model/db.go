package model

import "github.com/skudra-go/ant"

// DB holds the table of every model.
type DB struct {
	ant.Context

	Routes                ant.Table[Route]
	RouteAudits           ant.Table[RouteAudit]
	Directions            ant.Table[Direction]
	DirectionAudits       ant.Table[DirectionAudit]
	Stops                 ant.Table[Stop]
	StopAudits            ant.Table[StopAudit]
	Alerts                ant.Table[Alert]
	AlertAudits           ant.Table[AlertAudit]
	AlertDirections       ant.Table[AlertDirection]
	AlertDirectionAudits  ant.Table[AlertDirectionAudit]
	Timetables            ant.Table[Timetable]
	TimetableAudits       ant.Table[TimetableAudit]
	Vehicles              ant.Table[Vehicle]
	Departures            ant.Table[Departure]
	LiveDataSubscriptions ant.Table[LiveDataSubscription]
	SyncMetadata          ant.Table[SyncMetadata]
}
