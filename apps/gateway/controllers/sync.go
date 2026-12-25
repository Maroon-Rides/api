package controllers

import (
	"context"
	"net/http"

	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/services"
)

type SyncController struct {
	svc *services.SyncService
}

func NewSyncController(svc *services.SyncService) *SyncController {
	return &SyncController{svc: svc}
}

func (c *SyncController) RegisterRoutes(r *web.Router) {
	r.Post("/sync/stream", c.stream, web.Route{
		Access:  web.Public(),
		ID:      "syncStream",
		Summary: "Stream every change after the given acks as JSON lines. Each line is one SyncStreamLine",
		Status:  http.StatusOK,
	})
}

func (c *SyncController) stream(ctx context.Context, req dtos.SyncRequest) (web.Lines[dtos.SyncStreamLine], error) {
	plan, err := c.svc.Plan(req)
	return web.Lines[dtos.SyncStreamLine]{Write: func(add func(dtos.SyncStreamLine) error) error {
		return c.svc.Stream(ctx, plan, add)
	}}, err
}
