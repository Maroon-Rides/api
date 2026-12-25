// Package app lists every component of the requester.
package app

import (
	"github.com/bwees/gusset"

	"github.com/MaroonRides/api/apps/requester/jobs"
	"github.com/MaroonRides/api/apps/requester/metrics"
	"github.com/MaroonRides/api/apps/requester/repositories"
	"github.com/MaroonRides/api/apps/requester/services"
	"github.com/MaroonRides/api/internal/db"
)

const (
	Job        gusset.Layer = "job"
	Service    gusset.Layer = "service"
	Repository gusset.Layer = "repository"
	Metrics    gusset.Layer = "metrics"
	Database   gusset.Layer = "database"
	Location   gusset.Layer = "location"
)

type Config struct {
	DB db.Config `envPrefix:"DATABASE_"`
}

func New(Config) gusset.App {
	return gusset.App{
		Modules: []gusset.Module{{
			Name: "requester",
			Layers: gusset.Layers{
				Job: {
					jobs.NewSchedules,
					jobs.NewDatabaseListener,
				},
				Service: {
					services.NewDatabaseCleanupService,
					services.NewLiveDataService,
					services.NewRouteDataService,
					services.NewTimepointService,
					services.NewTimetableService,
				},
				Repository: {
					repositories.NewBusAPIClient,
					repositories.NewGTFSClient,
					repositories.NewRouteDataRepository,
					repositories.NewTimetableRepository,
				},
				Metrics:  {metrics.NewUpstreamMetrics},
				Database: {db.New, db.NewMigrator},
				Location: {services.NewServiceLocation},
			},
		}},
		Rules: gusset.Rules{
			Job:        {Service, Database},
			Service:    {Repository, Location},
			Repository: {Repository, Metrics, Database},
			Metrics:    {},
			Database:   {Database},
			Location:   {},
		},
	}
}
