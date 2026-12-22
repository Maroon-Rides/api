package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// A gateway refreshes the rows of routes that have clients. When the last client
// leaves, the row stays for the grace period, so a client that comes back soon
// finds the live data in place instead of starting a new fetch.
const (
	LiveDataSubscriptionRefreshInterval = 15 * time.Second
	LiveDataSubscriptionGracePeriod     = 30 * time.Second
	// The slack keeps a route active when one refresh is late.
	LiveDataSubscriptionActiveWithin = LiveDataSubscriptionRefreshInterval + 5*time.Second
	LiveDataSubscriptionStaleAfter   = LiveDataSubscriptionRefreshInterval + LiveDataSubscriptionGracePeriod
)

type LiveDataSubscription struct {
	bun.BaseModel `bun:"table:live_data_subscriptions"`

	ID uuid.UUID `bun:"id,type:uuid,pk,default:uuidv7()"`

	RouteID       uuid.UUID `bun:"routeId,type:uuid,notnull,unique:route_client_uq"`
	ClientID      uuid.UUID `bun:"clientId,type:uuid,notnull,unique:route_client_uq"`
	LastUpdatedAt time.Time `bun:"lastUpdatedAt,type:timestamp,notnull,default:current_timestamp"`

	Route *Route `bun:"rel:belongs-to,join:routeId=id,on_delete:CASCADE"`
}
