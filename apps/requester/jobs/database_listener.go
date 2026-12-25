package jobs

import (
	"context"
	"fmt"

	"github.com/bwees/gusset"
	"github.com/google/uuid"

	"github.com/MaroonRides/api/apps/requester/services"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/notify"
)

type DatabaseListener struct {
	db       *model.DB
	liveData *services.LiveDataService
}

func NewDatabaseListener(db *model.DB, liveData *services.LiveDataService) *DatabaseListener {
	return &DatabaseListener{db: db, liveData: liveData}
}

func (l *DatabaseListener) RegisterHandlers(h *gusset.Handlers) { h.Run(l.listen) }

func (l *DatabaseListener) listen(ctx context.Context) error {
	return notify.Listen(ctx, l.db.DB(), notify.Handlers{
		notify.LiveDataSubscriptionsChannel: l.subscriptionAdded,
	})
}

func (l *DatabaseListener) subscriptionAdded(ctx context.Context, payload string) error {
	routeID, err := uuid.Parse(payload)
	if err != nil {
		return fmt.Errorf("parse route id: %w", err)
	}
	return l.liveData.SubscriptionAdded(ctx, routeID)
}
