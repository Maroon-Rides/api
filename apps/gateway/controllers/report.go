package controllers

import (
	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/services"
)

const maxReportBodyBytes = 256 << 10

type ReportController struct {
	svc *services.ReportService
}

func NewReportController(svc *services.ReportService) *ReportController {
	return &ReportController{svc: svc}
}

func (c *ReportController) RegisterRoutes(r *web.Router) {
	r.Post("/reports", c.svc.Record, web.Route{
		Access:  web.Public(),
		ID:      "report",
		Summary: "Record client events. An event with an unknown type or a bad payload is dropped without failing the rest",
		MaxBody: maxReportBodyBytes,
	})
}
