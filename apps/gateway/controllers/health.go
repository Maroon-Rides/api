package controllers

import (
	"net/http"

	"github.com/bwees/gusset/web"
)

const healthRoute = "GET /healthz"

// HealthController answers the probes of deployments from before the gateway had /livez and /readyz.
type HealthController struct{}

func NewHealthController() *HealthController {
	return &HealthController{}
}

func (c *HealthController) RegisterRoutes(r *web.Router) {
	r.Handle(healthRoute, http.HandlerFunc(c.healthy), web.Route{Access: web.Public()})
}

func (*HealthController) healthy(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}
