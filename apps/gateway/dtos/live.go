package dtos

import (
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/MaroonRides/api/internal/db/model"
)

type SelectRoute struct {
	RouteID *uuid.UUID `json:"routeId"`
}

// LiveEvent is sent to the Socket.IO clients of a route under its type name, so a new format needs a new type.
type LiveEvent interface {
	WebsocketMessage() any
}

type RouteVehiclesV1 struct {
	RouteID  uuid.UUID     `json:"routeId"`
	Vehicles []LiveVehicle `json:"vehicles"`
}

type LiveVehicle struct {
	ID          uuid.UUID `json:"id"`
	DirectionID uuid.UUID `json:"directionId"`
	Name        string    `json:"name"`
	Lat         float64   `json:"lat"`
	Lon         float64   `json:"lon"`
	Heading     float64   `json:"heading"`
	Speed       float64   `json:"speed"`
	Passengers  int       `json:"passengers"`
	Capacity    int       `json:"capacity"`
	Amenities   []string  `json:"amenities"`
	SeenAt      time.Time `json:"seenAt"`
}

func NewRouteVehiclesV1(routeID uuid.UUID, vehicles []model.Vehicle) RouteVehiclesV1 {
	return RouteVehiclesV1{
		RouteID: routeID,
		Vehicles: lo.Map(vehicles, func(v model.Vehicle, _ int) LiveVehicle {
			return LiveVehicle{
				ID:          v.ID,
				DirectionID: v.DirectionID,
				Name:        v.Name,
				Lat:         v.Lat,
				Lon:         v.Lon,
				Heading:     v.Heading,
				Speed:       v.Speed,
				Passengers:  v.Passengers,
				Capacity:    v.Capacity,
				Amenities:   v.Amenities,
				SeenAt:      v.SeenAt,
			}
		}),
	}
}

func (e RouteVehiclesV1) WebsocketMessage() any {
	return WebsocketVehiclesMessage{Type: WebsocketMessageTypes.Vehicles, RouteVehiclesV1: e}
}

type RouteDeparturesV1 struct {
	RouteID    uuid.UUID       `json:"routeId"`
	Departures []LiveDeparture `json:"departures"`
}

type LiveDeparture struct {
	ID          uuid.UUID  `json:"id"`
	StopID      uuid.UUID  `json:"stopId"`
	ScheduledAt time.Time  `json:"scheduledAt"`
	EstimatedAt *time.Time `json:"estimatedAt"`
	IsCancelled bool       `json:"isCancelled"`
}

func NewRouteDeparturesV1(routeID uuid.UUID, departures []model.Departure) RouteDeparturesV1 {
	return RouteDeparturesV1{
		RouteID: routeID,
		Departures: lo.Map(departures, func(d model.Departure, _ int) LiveDeparture {
			return LiveDeparture{
				ID:          d.ID,
				StopID:      d.StopID,
				ScheduledAt: d.ScheduledAt,
				EstimatedAt: d.EstimatedAt,
				IsCancelled: d.IsCancelled,
			}
		}),
	}
}

func (e RouteDeparturesV1) WebsocketMessage() any {
	return WebsocketDeparturesMessage{Type: WebsocketMessageTypes.Departures, RouteDeparturesV1: e}
}
