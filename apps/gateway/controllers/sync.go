package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/services"
)

const JSONLinesContentType = "application/jsonlines+json"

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

func (c *SyncController) stream(ctx context.Context, req dtos.SyncRequest) (web.File, error) {
	plan, err := c.svc.Plan(req)
	if err != nil {
		return web.File{}, err
	}

	// The whole response is read before any of it is written, so a slow client never holds a database connection.
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	if err := c.svc.Stream(ctx, plan, func(line dtos.SyncStreamLine) error { return enc.Encode(line) }); err != nil {
		return web.File{}, err
	}
	return web.File{Name: "sync.jsonl", Type: JSONLinesContentType, Content: web.Bytes(body.Bytes())}, nil
}
