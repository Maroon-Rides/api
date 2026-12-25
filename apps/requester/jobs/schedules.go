// Package jobs says when the services of the requester run.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/bwees/gusset"

	"github.com/MaroonRides/api/apps/requester/services"
	"github.com/MaroonRides/api/internal/db/model"
)

// The names are the handler label of gusset_job_duration_seconds.
const (
	jobRouteData          = "route-data"
	jobVehicleLocations   = "vehicle-locations"
	jobDepartureTimes     = "departure-times"
	jobRouteKeys          = "route-keys"
	jobDatabaseCleanup    = "database-cleanup"
	jobTimetable          = "timetable"
	jobSubscriptionReaper = "subscription-reaper"
	jobTimepoints         = "timepoints"
)

const (
	// 02:00 does not exist on the day that daylight saving time starts, and cron skips that run.
	timetableTimes = "CRON_TZ=" + services.ServiceTimeZone + " 0 3 * * *"

	// A sync makes one upstream request for each stop and day, far past the one minute that gusset gives an attempt.
	slowTimeout = 30 * time.Minute

	// gusset waits 1s before the second attempt and 16s before the third, which is past the next run of a frequent job.
	frequentAttempts = 2

	routeDataAttempts = 3
)

type routeDataSync struct{}

type Schedules struct {
	jobs       *gusset.Jobs
	routeData  *services.RouteDataService
	liveData   *services.LiveDataService
	timetables *services.TimetableService
	timepoints *services.TimepointService
	cleanup    *services.DatabaseCleanupService
}

func NewSchedules(
	jobs *gusset.Jobs,
	routeData *services.RouteDataService,
	liveData *services.LiveDataService,
	timetables *services.TimetableService,
	timepoints *services.TimepointService,
	cleanup *services.DatabaseCleanupService,
) *Schedules {
	return &Schedules{jobs: jobs, routeData: routeData, liveData: liveData, timetables: timetables, timepoints: timepoints, cleanup: cleanup}
}

func (s *Schedules) RegisterHandlers(h *gusset.Handlers) {
	h.Every(10*time.Second, s.liveData.SyncActiveVehicles, gusset.HandlerOptions{Name: jobVehicleLocations, Attempts: frequentAttempts})
	h.Every(model.LiveDataSubscriptionRefreshInterval, s.liveData.ReapStaleSubscriptions, gusset.HandlerOptions{Name: jobSubscriptionReaper, Attempts: frequentAttempts})
	h.Every(30*time.Second, s.liveData.SyncSubscribedDepartures, gusset.HandlerOptions{Name: jobDepartureTimes, Timeout: slowTimeout})
	h.Every(30*time.Second, s.checkRouteKeys, gusset.HandlerOptions{Name: jobRouteKeys})
	h.Every(time.Hour, s.queueRouteData)
	h.Job(s.syncRouteData, gusset.HandlerOptions{Name: jobRouteData, Attempts: routeDataAttempts, Timeout: slowTimeout})
	h.Every(time.Hour, s.timepoints.Sync, gusset.HandlerOptions{Name: jobTimepoints, Timeout: slowTimeout})
	h.Every(12*time.Hour, s.cleanup.Cleanup, gusset.HandlerOptions{Name: jobDatabaseCleanup, Timeout: slowTimeout})
	h.Schedule(timetableTimes, s.timetables.Sync, gusset.HandlerOptions{Name: jobTimetable, Timeout: slowTimeout})
}

// OnStart covers a night that the requester was down for, since a schedule in memory does not know the runs it missed.
func (s *Schedules) OnStart(ctx context.Context) error {
	return s.jobs.RunSchedule(ctx, jobTimetable)
}

func (s *Schedules) checkRouteKeys(ctx context.Context) error {
	synced, err := s.routeData.RouteKeysSynced(ctx)
	if err != nil {
		return err
	}
	if synced {
		return nil
	}
	slog.WarnContext(ctx, "Route or direction keys have changed, triggering refresh of data.")
	return s.queueRouteData(ctx)
}

// queueRouteData keeps at most one sync waiting. The keys stay wrong while the bus API is down, and checkRouteKeys asks
// for a sync every 30 seconds.
func (s *Schedules) queueRouteData(ctx context.Context) error {
	return s.jobs.Enqueue(ctx, routeDataSync{}, gusset.EnqueueOptions{Unique: true})
}

func (s *Schedules) syncRouteData(ctx context.Context, _ routeDataSync) error {
	return s.routeData.Sync(ctx)
}
