package dtos

import "github.com/google/uuid"

type WebsocketMessageType string

var WebsocketMessageTypes = struct {
	Subscribe   WebsocketMessageType
	Unsubscribe WebsocketMessageType
	Ping        WebsocketMessageType
	Pong        WebsocketMessageType
	Error       WebsocketMessageType
	Vehicles    WebsocketMessageType
	Departures  WebsocketMessageType
}{
	Subscribe:   "subscribe",
	Unsubscribe: "unsubscribe",
	Ping:        "ping",
	Pong:        "pong",
	Error:       "error",
	Vehicles:    "vehicles",
	Departures:  "departures",
}

type WebsocketClientMessage struct {
	Type    WebsocketMessageType `json:"type"`
	RouteID uuid.UUID            `json:"routeId,omitzero"`
}

type WebsocketPongMessage struct {
	Type WebsocketMessageType `json:"type"`
}

type WebsocketErrorMessage struct {
	Type    WebsocketMessageType `json:"type"`
	Message string               `json:"message"`
}

type WebsocketVehiclesMessage struct {
	Type WebsocketMessageType `json:"type"`
	RouteVehiclesV1
}

type WebsocketDeparturesMessage struct {
	Type WebsocketMessageType `json:"type"`
	RouteDeparturesV1
}
