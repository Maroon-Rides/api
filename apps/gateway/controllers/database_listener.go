package controllers

import (
	"context"
	"fmt"

	"github.com/bwees/gusset"
	"github.com/google/uuid"

	"github.com/MaroonRides/api/apps/gateway/services"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/notify"
)

// DatabaseListener passes the row changes that Postgres reports to the websocket clients of this process.
type DatabaseListener struct {
	db       *model.DB
	handlers notify.Handlers
}

func NewDatabaseListener(db *model.DB, websocket *services.WebsocketService) *DatabaseListener {
	return &DatabaseListener{db: db, handlers: notify.Handlers{
		notify.LiveDataAvailableChannel: routeHandler(websocket.LiveDataAvailable),
		notify.VehiclesChannel:          routeHandler(websocket.VehiclesChanged),
		notify.DeparturesChannel:        routeHandler(websocket.DeparturesChanged),
	}}
}

// OnStart stops a gateway that cannot reach its database, so a rollout does not replace a working one.
func (l *DatabaseListener) OnStart(ctx context.Context) error {
	return l.db.DB().PingContext(ctx)
}

func (l *DatabaseListener) RegisterHandlers(h *gusset.Handlers) {
	h.Run(l.listen, gusset.RunOptions{EachProcess: true})
}

func (l *DatabaseListener) listen(ctx context.Context) error {
	return notify.Listen(ctx, l.db.DB(), l.handlers)
}

func routeHandler(handle func(context.Context, uuid.UUID) error) func(context.Context, string) error {
	return func(ctx context.Context, payload string) error {
		routeID, err := uuid.Parse(payload)
		if err != nil {
			return fmt.Errorf("parse route id: %w", err)
		}
		return handle(ctx, routeID)
	}
}
