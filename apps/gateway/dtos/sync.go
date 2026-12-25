package dtos

import "github.com/MaroonRides/api/internal/enum"

type SyncRequestType string

var SyncRequestTypes = struct {
	RoutesV1          SyncRequestType
	RoutesV2          SyncRequestType
	DirectionsV1      SyncRequestType
	StopsV1           SyncRequestType
	AlertsV1          SyncRequestType
	AlertDirectionsV1 SyncRequestType
	TimetablesV1      SyncRequestType
}{
	RoutesV1:          "RoutesV1",
	RoutesV2:          "RoutesV2",
	DirectionsV1:      "DirectionsV1",
	StopsV1:           "StopsV1",
	AlertsV1:          "AlertsV1",
	AlertDirectionsV1: "AlertDirectionsV1",
	TimetablesV1:      "TimetablesV1",
}

func (SyncRequestType) Values() []SyncRequestType {
	return enum.Values[SyncRequestType](SyncRequestTypes)
}

type SyncEntityType string

var SyncEntityTypes = struct {
	RouteV1                SyncEntityType
	RouteV2                SyncEntityType
	RouteDeleteV1          SyncEntityType
	RouteDeleteV2          SyncEntityType
	DirectionV1            SyncEntityType
	DirectionDeleteV1      SyncEntityType
	StopV1                 SyncEntityType
	StopDeleteV1           SyncEntityType
	AlertV1                SyncEntityType
	AlertDeleteV1          SyncEntityType
	AlertDirectionV1       SyncEntityType
	AlertDirectionDeleteV1 SyncEntityType
	TimetableV1            SyncEntityType
	TimetableDeleteV1      SyncEntityType

	SyncResetV1    SyncEntityType // wipe every synced table and ack, then sync again
	SyncCompleteV1 SyncEntityType
}{
	RouteV1:                "RouteV1",
	RouteV2:                "RouteV2",
	RouteDeleteV1:          "RouteDeleteV1",
	RouteDeleteV2:          "RouteDeleteV2",
	DirectionV1:            "DirectionV1",
	DirectionDeleteV1:      "DirectionDeleteV1",
	StopV1:                 "StopV1",
	StopDeleteV1:           "StopDeleteV1",
	AlertV1:                "AlertV1",
	AlertDeleteV1:          "AlertDeleteV1",
	AlertDirectionV1:       "AlertDirectionV1",
	AlertDirectionDeleteV1: "AlertDirectionDeleteV1",
	TimetableV1:            "TimetableV1",
	TimetableDeleteV1:      "TimetableDeleteV1",

	SyncResetV1:    "SyncResetV1",
	SyncCompleteV1: "SyncCompleteV1",
}

func (SyncEntityType) Values() []SyncEntityType { return enum.Values[SyncEntityType](SyncEntityTypes) }

// SyncProtocolVersion names the control lines and ack rules a client understands.
type SyncProtocolVersion int

var SyncProtocolVersions = struct {
	V1 SyncProtocolVersion
}{
	V1: 1,
}

func (SyncProtocolVersion) Values() []SyncProtocolVersion {
	return enum.Values[SyncProtocolVersion](SyncProtocolVersions)
}

type SyncRequest struct {
	Protocol SyncProtocolVersion `json:"protocol"`
	Types    []SyncRequestType   `json:"types" nullable:"true"`
	Acks     []string            `json:"acks,omitzero" nullable:"true"`
}

type SyncStreamLine struct {
	Type SyncEntityType `json:"type"`
	Ack  string         `json:"ack"`
	Data any            `json:"data"`
}

func (SyncStreamLine) Variants() map[SyncEntityType]any { return SyncPayloads }
