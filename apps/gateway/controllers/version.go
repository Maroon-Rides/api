package controllers

import (
	"context"

	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/config"
	"github.com/MaroonRides/api/apps/gateway/services"
)

type VersionController struct {
	sessions *services.SessionService
}

func NewVersionController(sessions *services.SessionService) *VersionController {
	return &VersionController{sessions: sessions}
}

func (c *VersionController) RegisterRoutes(r *web.Router) {
	r.Get("/version/supported", c.supportedVersion, web.Route{
		Access:  web.Public(),
		ID:      "getSupportedVersion",
		Summary: "Get the minimum supported version that the server supports communicating with",
	})
}

// A browser cannot set its user agent, so the app names itself in the two headers on every platform.
type SupportedVersionRequest struct {
	Platform string `header:"X-App-Platform"`
	Version  string `header:"X-App-Version"`
	Client   web.Client
}

type SupportedVersionResponse struct {
	Version string `json:"version"`
}

// The app checks its version once per launch, so each call is one session.
func (c *VersionController) supportedVersion(_ context.Context, in SupportedVersionRequest) (SupportedVersionResponse, error) {
	c.sessions.Started(in.Platform, in.Version, in.Client.UserAgent)
	return SupportedVersionResponse{Version: config.MinimumSupportedVersion}, nil
}
