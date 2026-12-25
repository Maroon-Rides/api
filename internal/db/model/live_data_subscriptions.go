package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

// A gateway refreshes the rows of routes that have clients, so a stale row has none.
// The margin is short because a poll with no clients costs as much as the fetch it can save.
const (
	LiveDataSubscriptionRefreshInterval = 15 * time.Second
	LiveDataSubscriptionStaleAfter      = LiveDataSubscriptionRefreshInterval + 5*time.Second
)

type LiveDataSubscription struct {
	ID uuid.UUID `ant:"default=uuidv7()"`

	RouteID       uuid.UUID `ant:"column=routeId"`
	ClientID      uuid.UUID `ant:"column=clientId"`
	LastUpdatedAt time.Time `ant:"column=lastUpdatedAt,default=CURRENT_TIMESTAMP"`

	Route *Route
}

var LiveDataSubscriptions = ant.Fields[LiveDataSubscription]()

func (LiveDataSubscription) Configure(b *ant.ModelBuilder[LiveDataSubscription]) {
	b.Table("live_data_subscriptions")
	b.Column(&LiveDataSubscriptions.LastUpdatedAt).Type("timestamp")
	b.Index(&LiveDataSubscriptions.RouteID).And(&LiveDataSubscriptions.ClientID).Unique().Name("route_client_uq")
	b.BelongsTo(&LiveDataSubscriptions.Route).OnDelete(ant.Cascade).NoIndex()
}
