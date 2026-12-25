package model

import "github.com/MaroonRides/api/internal/db/sync"

var SyncTables = []sync.Table{
	sync.For(Routes, RouteAudits, "routeId"),
	sync.For(Directions, DirectionAudits, "directionId"),
	sync.For(Stops, StopAudits, "stopId"),
	sync.For(Alerts, AlertAudits, "alertId"),
	sync.For(AlertDirections, AlertDirectionAudits, "alertDirectionId"),
	sync.For(Timetables, TimetableAudits, "timetableId"),
}
