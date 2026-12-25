package controllers

import (
	"context"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/services"
)

const (
	liveRoute        = "/live"
	selectRouteEvent = "selectRoute"
)

// LiveController serves the live data of /api/ws to Socket.IO clients. Each route has one room, named by its ID.
type LiveController struct {
	svc *services.WebsocketService
}

func NewLiveController(svc *services.WebsocketService) *LiveController {
	return &LiveController{svc: svc}
}

func (c *LiveController) RegisterRoutes(r *web.Router) {
	// Long-polling needs each request of a connection to reach the same gateway, and nothing in front of them does that.
	l := r.Live(liveRoute, web.LiveRoute{Access: web.Public(), Transports: []web.Transport{web.WebSocket}})
	l.Send(func(e dtos.RouteVehiclesV1) ([]web.Room, dtos.RouteVehiclesV1) { return routeRooms(e.RouteID), e })
	l.Send(func(e dtos.RouteDeparturesV1) ([]web.Room, dtos.RouteDeparturesV1) { return routeRooms(e.RouteID), e })
	l.On(selectRouteEvent, c.selectRoute)
	l.OnJoinRoom(c.joined)
	l.OnLeaveRoom(c.left)
}

func (c *LiveController) selectRoute(ctx context.Context, conn *web.Connection, in dtos.SelectRoute) (gusset.None, error) {
	if in.RouteID == nil {
		return gusset.None{}, conn.SetRooms(ctx)
	}
	routeID := *in.RouteID

	if err := c.svc.CheckRoute(ctx, routeID); err != nil {
		return gusset.None{}, err
	}
	if err := conn.SetRooms(ctx, routeRooms(routeID)...); err != nil {
		return gusset.None{}, err
	}
	events, err := c.svc.FirstLiveEvents(ctx, routeID)
	if err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, conn.Send(lo.ToAnySlice(events)...)
}

func (c *LiveController) joined(ctx context.Context, room web.Room) error {
	routeID, err := uuid.Parse(string(room))
	if err != nil {
		return err
	}
	return c.svc.LiveClientJoined(ctx, routeID)
}

func (c *LiveController) left(_ context.Context, room web.Room) error {
	routeID, err := uuid.Parse(string(room))
	if err != nil {
		return err
	}
	c.svc.LiveClientLeft(routeID)
	return nil
}

func routeRooms(routeID uuid.UUID) []web.Room {
	return []web.Room{web.Room(routeID.String())}
}
