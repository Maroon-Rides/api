// Package app lists every component of the gateway.
package app

import (
	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/apps/gateway/config"
	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/middleware"
	"github.com/MaroonRides/api/apps/gateway/repositories"
	"github.com/MaroonRides/api/apps/gateway/services"
	"github.com/MaroonRides/api/internal/db"
)

const (
	Controller gusset.Layer = "controller"
	Middleware gusset.Layer = "middleware"
	Service    gusset.Layer = "service"
	Repository gusset.Layer = "repository"
	Metrics    gusset.Layer = "metrics"
	Database   gusset.Layer = "database"
)

var gateway = gusset.Module{
	Name: "gateway",
	Layers: gusset.Layers{
		Controller: {
			controllers.NewHealthController,
			controllers.NewReportController,
			controllers.NewSyncController,
			controllers.NewTripPlanController,
			controllers.NewVersionController,
			controllers.NewWebsocketController,
			controllers.NewDatabaseListener,
		},
		Middleware: {middleware.NewCompression},
		Service: {
			services.NewReportService,
			services.NewSessionService,
			services.NewSyncService,
			services.NewTripPlanService,
			services.NewWebsocketService,
		},
		Repository: {
			repositories.NewBusAPIClient,
			repositories.NewLiveDataRepository,
			repositories.NewSyncRepository,
			repositories.NewTripPlanRepository,
		},
		Metrics: {
			metrics.NewReportMetrics,
			metrics.NewSessionMetrics,
			metrics.NewSyncMetrics,
			metrics.NewWebsocketMetrics,
		},
		Database: {db.New},
	},
}

func New(c config.Config) gusset.App {
	c.Web.Port = config.DefaultPort
	// Every route serves public data, so any site may use it.
	c.Web.Origins = []string{"*"}

	return gusset.App{
		Modules: []gusset.Module{gateway, web.Module(c.Web)},
		Rules: gusset.Rules{
			Controller: {Service, Database},
			Middleware: {},
			Service:    {Repository, Metrics},
			Repository: {Repository, Database},
			Metrics:    {},
			Database:   {},
		},
	}
}
