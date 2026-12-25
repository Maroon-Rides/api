package controllers

import (
	"net/http"

	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/services"
)

type TripPlanController struct {
	svc *services.TripPlanService
}

func NewTripPlanController(svc *services.TripPlanService) *TripPlanController {
	return &TripPlanController{svc: svc}
}

func (c *TripPlanController) RegisterRoutes(r *web.Router) {
	r.Post("/trip-plan", c.svc.Plan, web.Route{
		Access:  web.Public(),
		ID:      "planTrip",
		Summary: "Plan a trip between two coordinates",
		Status:  http.StatusOK,
	})
}
